import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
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
    expect(rows().flatMap(r => [...r.querySelectorAll('.log-reason')])).toHaveLength(1)
  })

  it('shows a value that was recorded only as binary', async () => {
    const accepted = api.events.find(e => e.id === homeFirst)!
    api.stubDashboardFetch([{ ...accepted, data: { ...accepted.data, message: { binary: btoa('plain') } } }])

    const { row } = await mountMessages()

    expect(text(row(homeFirst).querySelector('.log-detail'))).toBe('plain')
  })

  it('leaves only the failed messages with Only failed', async () => {
    api.stubDashboardFetch([api.rejected, ...api.events])
    const { messages, rows } = await mountMessages()
    const onlyFailed = messages.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 1')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([api.rejected.id])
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
    expect(rows()).toHaveLength(12)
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
