import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { addFilter, addFilterMenu, single, text } from '@/test-support/dom-queries'
import { newId } from '@/test-support/new-event-id'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the dashboard tab in which the user is, and the page that a link leads to
vi.mock('@/composables/use-tabs', () => ({
  useTabs: () => ({ activeId: ref(7), dashboardPathOf: (link: HTMLAnchorElement) => link.getAttribute('href') ?? undefined }),
}))
// the detail panel of a selected row needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaMessages: typeof import('./KafkaMessages.vue').default

const topic = 'mokapi.shop.products'
const templateTopic = 'orders.{region}.{eventType}'

// The message log of one cluster, of all clusters, of one topic, of a template of topics or of one client.
async function mountMessages(place: 'cluster' | 'all' | 'topic' | 'template' | 'client' = 'cluster', query = '') {
  const service = api.clusters[0] as unknown as KafkaService
  const serviceName = encodeURIComponent(service.name)
  const props = {
    all: {}, cluster: { service }, topic: { service, addressName: topic }, template: { service, addressName: templateTopic },
    client: { service, clientId: 'consumer-1', hideWhenEmpty: true },
  }[place]
  const topicPath = (name: string) => `/kafka/service/${serviceName}/topics/${encodeURIComponent(name)}`
  const path = {
    all: '/kafka/log/x', cluster: `/kafka/log/${serviceName}`, topic: topicPath(topic), template: topicPath(templateTopic),
    client: `/kafka/service/${serviceName}/clients/consumer-1`,
  }[place]
  const { wrapper: messages, router } = await api.mountAt(KafkaMessages, props, `${path}${query}`)

  const rows = () => [...messages.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...messages.element.querySelectorAll('thead th')].map(th => text(th))
  const state = () => text(messages.element.querySelector('.state-message h3'))
  return { messages, router, rows, row, headers, state }
}

describe('KafkaMessages', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaMessages = (await import('./KafkaMessages.vue')).default
  })

  afterEach(resetDashboard)

  it.each([
    ['all', ['Time', 'Message', 'Cluster']],
    ['cluster', ['Time', 'Message']],
    ['topic', ['Time', 'Message']],
  ] as const)('the log of %s has the columns %s', async (place, columns) => {
    const { headers } = await mountMessages(place)

    expect(headers()).toEqual(columns)
  })

  it('names the cluster of a message in the log of all clusters', async () => {
    const { row } = await mountMessages('all')

    expect(text(row(newId(1)).querySelector('.log-service'))).toBe('Kafka World')
  })

  it.each(['cluster', 'topic'] as const)('shows topic and key, the value below them (%s)', async place => {
    const { row, router } = await mountMessages(place)

    const links = row(newId(1)).querySelectorAll('a')
    expect(links).toHaveLength(1)
    expect([...links[0].children].map(x => text(x))).toEqual([topic, 'GGOEWXXX0829'])
    expect(links[0].getAttribute('href')).toBe(router.resolve({ name: 'kafkaMessage', params: { id: newId(1) } }).href)
    expect(text(row(newId(1)).querySelector('.log-detail'))).toMatch(/^{"id":"GGOEWXXX0829",/)
    expect(text(row(newId(1)).querySelector('.log-time'))).toMatch(/\d\d:\d\d:\d\d$/)
    expect(row(newId(1)).querySelector('.log-time')!.getAttribute('title')).toBe(formatDateTime('2025-03-01T10:00:00+01:00'))
  })

  // a rejected message of the Kafka mock: no offset and no messageId, key and value only in `binary`
  it('shows the reason of a rejected message instead of its value, and no badge', async () => {
    const id = newId(9)
    const { rows, row } = await mountMessages()

    const rejected = row(id)
    expect(text(rejected.querySelector('.log-reason'))).toBe('Rejected: unknown topic mokapi.shop.payments')
    expect(rejected.querySelector('.log-detail')).toBeNull()
    expect(text(rejected.querySelector('.log-sub'))).toBe('PAY-1001')
    expect(rows().flatMap(r => [...r.querySelectorAll('.badge')])).toEqual([])
    expect(rows().flatMap(r => [...r.querySelectorAll('.log-reason')])).toHaveLength(3)
  })

  it('names a script error of an accepted message', async () => {
    const accepted = api.events.find(e => e.id === newId(1))!
    api.stubDashboardFetch([{ ...accepted, failure: { status: 'Script error', reason: 'audit is not defined' } }])

    const { row } = await mountMessages()

    expect(text(row(newId(1)).querySelector('.log-reason'))).toBe('Script error: audit is not defined')
  })

  it('shows a value that was recorded only as binary, and leaves a missing key out', async () => {
    const accepted = api.events.find(e => e.id === newId(1))!
    api.stubDashboardFetch([{ ...accepted, data: { ...accepted.data, key: null, message: { binary: btoa('plain') } } }])

    const { row } = await mountMessages()

    expect(row(newId(1)).querySelector('.log-sub')).toBeNull()
    expect(text(row(newId(1)).querySelector('.log-detail'))).toBe('plain')
  })

  it('greys out a deleted message', async () => {
    const accepted = api.events.find(e => e.id === newId(1))!
    api.stubDashboardFetch([{ ...accepted, data: { ...accepted.data, deleted: true } }])

    const { row } = await mountMessages()

    expect(row(newId(1)).classList).toContain('deleted')
  })

  it('shows the first violation of a message rejected by its schema in one line', async () => {
    const { row } = await mountMessages()

    const reason = (id: string) => text(row(id).querySelector('.log-reason'))
    expect(reason('a0000000-0000-4000-8000-000000000010')).toBe('Rejected: /userId: integer 0 is less than minimum value of 1 (+1 more)')
    expect(reason('a0000000-0000-4000-8000-000000000011')).toBe("Rejected: key: string 'alice' does not match regex pattern '^user-[0-9]+$'")
  })

  it('counts the failed messages and leaves only them with Only failed', async () => {
    const { messages, rows } = await mountMessages()
    const onlyFailed = messages.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 3')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual(['09', '10', '11'].map(n => `a0000000-0000-4000-8000-0000000000${n}`))
  })

  it('says what fills a log without messages', async () => {
    api.stubDashboardFetch([])

    const { messages, state } = await mountMessages()

    expect(state()).toBe('No messages yet')
    expect(text(messages.element)).toContain('A message shows up here as soon as a client or a script produces it to a topic.')
  })

  it('says that nothing failed, and that a filter has no match', async () => {
    api.stubDashboardFetch([api.events.find(e => e.id === newId(1))!])
    const { messages, state } = await mountMessages()

    await messages.get('button.only-failed').trigger('click')
    await flushPromises()
    expect(state()).toBe('Nothing failed')

    localStorage.clear()
    api.stubDashboardFetch([])
    localStorage.setItem('kafka-messages-filter-Kafka World', JSON.stringify({ partition: '9' }))
    const filtered = await mountMessages()
    expect(filtered.state()).toBe('No message matches the filter')
  })

  it('says why the messages could not be loaded', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('Failed to fetch'))))

    const { state } = await mountMessages()

    expect(state()).toBe('Messages could not be loaded')
  })

  it('has Newer, Older and the way back to the log in the panel', async () => {
    const { messages, row } = await mountMessages()

    row(newId(1)).querySelector<HTMLElement>('a')!.click()
    await flushPromises()

    const panel = messages.get('[aria-label="Message details"]')
    expect(panel.findAll('.log-detail-actions button').map(b => b.text())).toEqual(['Messages', 'Newer', 'Older', ''])
  })

  it('scrolls a row of its table into view after an arrow key', async () => {
    // jsdom has none. On the prototype, because logs of earlier tests still listen to the keys.
    const scrollIntoView = vi.fn()
    Element.prototype.scrollIntoView = scrollIntoView
    const { messages, row } = await mountMessages()
    row(newId(1)).querySelector<HTMLElement>('a')!.click()
    await flushPromises()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }))
    await flushPromises()

    expect(scrollIntoView.mock.contexts.some(x => messages.element.contains(x as Node))).toBe(true)
    expect(scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  })

  it('shows the not found state in the panel for a message that is gone', async () => {
    const { messages, rows } = await mountMessages('cluster', '?message=00000000-0000-4000-8000-000000000000')

    const panelText = text(messages.get('[aria-label="Message details"]').element)
    expect(panelText).toContain('Kafka message not found')
    expect(panelText).toContain('Event store size')
    expect(panelText).not.toContain('Full details')
    expect(rows()).toHaveLength(15)
  })

  it('opens the panel with the message of the address', async () => {
    const { messages } = await mountMessages('cluster', `?message=${newId(1)}`)

    expect(text(messages.get('[aria-label="Message details"] [role="tabpanel"]').element)).toContain('GGOEWXXX0829')
  })

  it('hides the log of a client without messages', async () => {
    const service = api.clusters[0] as unknown as KafkaService
    const { wrapper } = await api.mountAt(KafkaMessages, { service, clientId: 'consumer', hideWhenEmpty: true },
      `/kafka/service/${encodeURIComponent(service.name)}/clients/consumer`)

    expect((wrapper.element as HTMLElement).style.display).toBe('none')
  })

  it('keeps the log of a client when its filter has no result', async () => {
    localStorage.setItem('kafka-messages-filter-Kafka World-client-consumer-1', JSON.stringify({ partition: '9' }))

    const { messages, rows } = await mountMessages('client')

    expect((messages.element as HTMLElement).style.display).not.toBe('none')
    expect(messages.findAll('.filter-chip-label').map(chip => chip.text())).toEqual(['Partition: 9'])
    expect(rows()).toHaveLength(0)
  })

  // Add filter, the editor of the field, Escape: as the user adds a filter
  async function filterBy(messages: Awaited<ReturnType<typeof mountMessages>>['messages'], field: string, value: string) {
    await addFilter(messages, field)
    const editor = messages.get('.filter-popover')
    await editor.get(field === 'Cluster' ? 'select' : 'input').setValue(value)
    await editor.trigger('keydown', { key: 'Escape' })
    await flushPromises()
  }

  it.each([
    ['Topic', topic, 8, newId(1)],
    ['Client', 'consumer-1', 4, newId(1)],
  ])('has the filter %s, which keeps the messages of %s', async (field, value, count, id) => {
    const { messages, rows, row } = await mountMessages()

    await filterBy(messages, field, value)

    expect(messages.findAll('.filter-chip-label').map(chip => chip.text())).toEqual([`${field}: ${value}`])
    expect(rows()).toHaveLength(count)
    expect(row(id)).toBeDefined()
  })

  it('has the filter Cluster, which the log of all clusters offers', async () => {
    const { messages, rows } = await mountMessages('all')

    await filterBy(messages, 'Cluster', 'Kafka World')

    expect(messages.findAll('.filter-chip-label').map(chip => chip.text())).toEqual(['Cluster: Kafka World'])
    expect(rows()).toHaveLength(15)
  })

  it.each([
    ['all', ['Cluster', 'Topic', 'Partition', 'Client']],
    ['cluster', ['Topic', 'Partition', 'Client']],
    ['topic', ['Partition', 'Client']],
    ['template', ['Partition', 'Client']],
    ['client', ['Topic', 'Partition']],
  ] as const)('does not offer the fields that the log of %s fixes', async (place, fields) => {
    const { messages } = await mountMessages(place)

    expect(await addFilterMenu(messages)).toEqual(fields)
  })

  it('keeps a filter for each place of the log', async () => {
    localStorage.setItem('kafka-messages-filter-Kafka World', JSON.stringify({ partition: '1' }))

    const cluster = await mountMessages('cluster')
    expect(cluster.messages.findAll('.filter-chip-label').map(chip => chip.text())).toEqual(['Partition: 1'])
    expect(cluster.rows()).toHaveLength(1)

    const forTopic = await mountMessages('topic')
    expect(forTopic.messages.findAll('.filter-chip-label')).toHaveLength(0)
    expect(forTopic.rows()).toHaveLength(8)

    const forClient = await mountMessages('client')
    expect(forClient.messages.findAll('.filter-chip-label')).toHaveLength(0)
    expect(forClient.rows()).toHaveLength(4)
  })

  it('has the visible heading "Messages" in the view of a client', async () => {
    const service = api.clusters[0] as unknown as KafkaService
    const clientId = 'consumer-1'
    const { wrapper } = await api.mountAt(KafkaMessages, { service, clientId, hideWhenEmpty: true },
      `/kafka/service/${encodeURIComponent(service.name)}/clients/${clientId}`)

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Messages')
    expect(heading.classes()).not.toContain('visually-hidden')
  })
})

// The log of a topic in the frame of a service (see `LogRole`): on the left it is filtered by the topic and owns the selection, in
// the view of the topic on the right it only opens a message.
describe('KafkaMessages in the frame of a service', () => {
  const template = 'orders.{region}.{eventType}'
  const instance = 'orders.us.created'
  let place: HTMLElement

  beforeEach(async () => {
    // the right side of the service, where the panel of the log on the left is shown
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadKafkaDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    KafkaMessages = (await import('./KafkaMessages.vue')).default
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | 'opener' | 'link', props: Record<string, unknown>, query = '') {
    const { withLogRole } = await import('@/test-support/log-role-host')
    const service = api.clusters[0] as unknown as KafkaService
    return api.mountAt(withLogRole(KafkaMessages, role), { service, ...props }, `/kafka/service/Kafka%20World/topics/${topic}${query}`)
  }

  it('shows the topic that filters the log on the left as a chip', async () => {
    const { wrapper } = await mountAs('owner', { addressName: topic })

    expect(text(wrapper.get('.entry-chip').element)).toBe(`Topic: ${topic}`)
  })

  it('shows an instance of a template topic with its own name, the log shows its messages only', async () => {
    const { wrapper } = await mountAs('owner', { addressName: template, instanceName: instance })

    expect(text(wrapper.get('.entry-chip').element)).toBe(`Topic: ${instance}`)
    expect(wrapper.findAll('tbody tr')).toHaveLength(3)
  })

  it('shows the template of topics with its name', async () => {
    const { wrapper } = await mountAs('owner', { addressName: template })

    expect(text(wrapper.get('.entry-chip').element)).toBe(`Topic: ${template}`)
  })

  it('shows no chip for the log of the whole cluster, nor for the log in the view of the topic', async () => {
    expect((await mountAs('owner', {})).wrapper.find('.entry-chip').exists()).toBe(false)
    expect((await mountAs('opener', { addressName: topic })).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('removes the chip with the log of the cluster, where the message stays', async () => {
    const { wrapper, router } = await mountAs('owner', { addressName: topic }, `?message=${newId(1)}#tab-messages`)

    await wrapper.get('.entry-chip button').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(`/kafka/service/Kafka%20World?message=${newId(1)}#tab-messages`))
  })

  it('has Open as tab as an icon on the left only', async () => {
    const owner = (await mountAs('owner', {}, '?refresh=5')).wrapper
    const opener = (await mountAs('opener', { addressName: topic }, '?refresh=5')).wrapper

    expect(owner.get('a[aria-label="Open as tab"]').attributes('href')).toBe('/kafka/log/Kafka%20World?refresh=5')
    expect(opener.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('opens the message in the frame, without a panel of its own, when a row of the log in the topic view is clicked', async () => {
    const { wrapper, router } = await mountAs('opener', { addressName: topic }, '#tab-messages')

    await wrapper.get('tbody tr').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.message).toBeDefined())
    expect(router.currentRoute.value.hash).toBe('#tab-messages')
    expect(wrapper.find('[aria-label="Message details"]').exists()).toBe(false)
  })

  it('goes to the page of the message when a row of the log in a search is clicked, without a panel', async () => {
    const { wrapper, router } = await mountAs('link', { addressName: topic })
    const row = wrapper.get('tbody tr')
    const page = row.get('a').attributes('href')!
    expect(page).toContain('/kafka/message')

    await row.trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(page))
    expect(wrapper.find('[aria-label="Message details"]').exists()).toBe(false)
  })

  describe('the panel of the log on the left', () => {
    const back = () => vi.waitFor(() => {
      const button = place.querySelector('.log-detail-back')
      expect(button).not.toBeNull()
      return button!
    })

    it('leads back to the topic of the entry, whatever the room is', async () => {
      await mountAs('owner', { addressName: template, instanceName: instance }, `?message=${newId(1)}`)

      const button = await back()

      expect(text(button)).toBe(instance)
      expect(button.classList).not.toContain('narrow-only')
    })

    it('leads back to the log in a log tab, where there is room for one side only', async () => {
      await mountAs('owner', {}, `?message=${newId(1)}`)

      const button = await back()

      expect(text(button)).toBe('Messages')
      expect(button.classList).toContain('narrow-only')
    })
  })
})
