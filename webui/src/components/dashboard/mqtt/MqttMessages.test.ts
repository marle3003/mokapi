import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the dashboard tab in which the user is
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the detail panel of a selected row needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttMessages: typeof import('./MqttMessages.vue').default

// The message events of the MQTT mock (e2e/mocks/mqtt.ts), see message-log.spec.ts.
const homeFirst = '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8'
const instance123First = '0d39cc83-2eda-4b36-9645-107186ae401d'

// The message log of the cluster, of all clusters or of one topic.
async function mountMessages(addressName?: string, query = '', allClusters = false) {
  const service = api.clusters[0] as unknown as MqttService
  const serviceName = encodeURIComponent(service.name)
  const location = addressName
    ? `/mqtt/service/${serviceName}/topics/${encodeURIComponent(addressName)}${query}`
    : `/mqtt/log/${serviceName}${query}`
  const props = allClusters ? {} : { service, addressName }
  const { wrapper: messages, router } = await api.mountAt(MqttMessages, props, location)

  const rows = () => [...messages.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...messages.element.querySelectorAll('thead th')].map(th => text(th))
  return { messages, router, rows, row, headers }
}

describe('MqttMessages', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttMessages = (await import('./MqttMessages.vue')).default
  })

  afterEach(resetDashboard)

  it('has the columns Time and Message, and Cluster in the log of all clusters', async () => {
    expect((await mountMessages()).headers()).toEqual(['Time', 'Message'])

    const all = await mountMessages(undefined, '', true)
    expect(all.headers()).toEqual(['Time', 'Message', 'Cluster'])
    expect(text(all.row(homeFirst).querySelector('.log-service'))).toBe('MQTT Temperature Sensor API')
  })

  it.each([undefined, 'home/livingroom/temperature'])('shows the topic as link and the value below it (topic view: %s)', async addressName => {
    const { row, router } = await mountMessages(addressName)

    const links = row(homeFirst).querySelectorAll('a')
    expect(links).toHaveLength(1)
    expect(text(links[0])).toBe('home/livingroom/temperature')
    expect(links[0].getAttribute('href')).toBe(router.resolve({ name: 'mqttMessage', params: { id: homeFirst } }).href)
    expect(text(row(homeFirst).querySelector('.log-detail'))).toMatch(/^{"sensorId":"12345","temperature":30,/)
  })

  it('shows the instance of each message in a template topic view', async () => {
    const { row } = await mountMessages('sensors/{sensorId}/data')

    expect(text(row(instance123First).querySelector('a'))).toBe('sensors/123/data')
  })

  it('shows the reason of a rejected message instead of its value, and no badge', async () => {
    api.stubDashboardFetch([api.rejected, ...api.events])

    const { rows, row } = await mountMessages()

    const rejected = row(api.rejected.id)
    expect(text(rejected.querySelector('.log-reason'))).toBe(`Rejected: ${api.rejected.failure.reason}`)
    expect(rejected.querySelector('.log-detail')).toBeNull()
    expect(rows().flatMap(r => [...r.querySelectorAll('.badge')])).toEqual([])
    expect(rows().flatMap(r => [...r.querySelectorAll('.log-reason')])).toHaveLength(2)
  })

  it('shows a value that was recorded only as binary', async () => {
    const accepted = api.events.find(e => e.id === homeFirst)!
    api.stubDashboardFetch([{ ...accepted, data: { ...accepted.data, message: { binary: btoa('plain') } } }])

    const { row } = await mountMessages()

    expect(text(row(homeFirst).querySelector('.log-detail'))).toBe('plain')
  })

  it('shows the first violation of a message rejected by its schema in one line', async () => {
    const { row } = await mountMessages()

    expect(text(row('3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0b').querySelector('.log-reason')))
      .toBe('Rejected: /temp: invalid type, expected number but got string (+1 more)')
  })

  it('leaves only the failed messages with Only failed', async () => {
    api.stubDashboardFetch([api.rejected, ...api.events])
    const { messages, rows } = await mountMessages()
    const onlyFailed = messages.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 2')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([api.rejected.id, '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0b'])
  })

  it('says what fills a log without messages', async () => {
    api.stubDashboardFetch([])

    const { messages } = await mountMessages()

    expect(text(messages.element.querySelector('.state-message h3'))).toBe('No messages yet')
    expect(text(messages.element)).toContain('A message shows up here as soon as a client or a script publishes it.')
  })

  it('has Newer, Older and the way back to the log in the panel', async () => {
    const { messages, row } = await mountMessages()

    row(homeFirst).querySelector<HTMLElement>('a')!.click()
    await flushPromises()

    const panel = messages.get('[aria-label="Message details"]')
    expect(panel.findAll('.log-detail-actions button').map(b => b.text())).toEqual(['Messages', 'Newer', 'Older', ''])
  })

  it('shows the not found state in the panel for a message that is gone', async () => {
    const { messages, rows } = await mountMessages(undefined, '?message=00000000-0000-4000-8000-000000000000')

    const panel = messages.get('[aria-label="Message details"]').element
    expect(text(panel.querySelector('h2'))).toBe('MQTT message not found')
    expect(rows()).toHaveLength(13)
  })

  it('has the visible heading "Messages" in the view of a client', async () => {
    const service = api.clusters[0] as unknown as MqttService
    const clientId = 'mqtt-client-1'
    const { wrapper } = await api.mountAt(MqttMessages, { service, clientId, hideWhenEmpty: true },
      `/mqtt/service/${encodeURIComponent(service.name)}/clients/${clientId}`)

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Messages')
    expect(heading.classes()).not.toContain('visually-hidden')
  })
})

// The log of a topic in the frame of a service (see `LogRole`): on the left it is filtered by the topic and owns the selection, in
// the view of the topic on the right it only opens a message.
describe('MqttMessages in the frame of a service', () => {
  const topic = 'home/livingroom/temperature'
  const template = 'sensors/{sensorId}/data'
  const instance = 'sensors/123/data'
  let place: HTMLElement

  beforeEach(async () => {
    // the right side of the service, where the panel of the log on the left is shown
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadMqttDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    MqttMessages = (await import('./MqttMessages.vue')).default
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | 'opener', props: Record<string, unknown>, query = '') {
    const { withLogRole } = await import('@/test-support/log-role-host')
    const service = api.clusters[0] as unknown as MqttService
    return api.mountAt(withLogRole(MqttMessages, role), { service, ...props }, `/mqtt/service/${encodeURIComponent(service.name)}/topics/${encodeURIComponent(topic)}${query}`)
  }

  it('shows the topic that filters the log on the left as a chip', async () => {
    const { wrapper } = await mountAs('owner', { addressName: topic })

    expect(text(wrapper.get('.entry-chip').element)).toBe(`Topic: ${topic}`)
  })

  it('shows an instance of a template topic with its own name, the log shows its messages only', async () => {
    const { wrapper } = await mountAs('owner', { addressName: template, instanceName: instance })

    expect(text(wrapper.get('.entry-chip').element)).toBe(`Topic: ${instance}`)
    expect(wrapper.findAll('tbody tr').map(row => text(row.get('a').element))).toEqual([instance, instance, instance])
  })

  it('shows no chip for the log of the whole cluster, nor for the log in the view of the topic', async () => {
    expect((await mountAs('owner', {})).wrapper.find('.entry-chip').exists()).toBe(false)
    expect((await mountAs('opener', { addressName: topic })).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('removes the chip with the log of the cluster, where the message stays', async () => {
    const { wrapper, router } = await mountAs('owner', { addressName: topic }, `?message=${homeFirst}#tab-messages`)

    await wrapper.get('.entry-chip button').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(`/mqtt/service/MQTT%20Temperature%20Sensor%20API?message=${homeFirst}#tab-messages`))
  })

  it('has Open as tab as an icon on the left only', async () => {
    const owner = (await mountAs('owner', {})).wrapper
    const opener = (await mountAs('opener', { addressName: topic })).wrapper

    expect(owner.get('a[aria-label="Open as tab"]').attributes('href')).toBe('/mqtt/log/MQTT%20Temperature%20Sensor%20API')
    expect(opener.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('leads back from the panel to the topic of the entry, or to the log in a log tab', async () => {
    await mountAs('owner', { addressName: template, instanceName: instance }, `?message=${instance123First}`)
    const button = await vi.waitFor(() => place.querySelector('.log-detail-back')!)

    expect(text(button)).toBe(instance)
    expect(button.classList).not.toContain('narrow-only')

    place.replaceChildren()
    await mountAs('owner', {}, `?message=${homeFirst}`)
    const logTabButton = await vi.waitFor(() => place.querySelector('.log-detail-back')!)

    expect(text(logTabButton)).toBe('Messages')
    expect(logTabButton.classList).toContain('narrow-only')
  })
})
