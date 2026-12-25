import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaMessages: typeof import('./KafkaMessages.vue').default

const newId = (n: number) => `a0000000-0000-4000-8000-00000000000${n}`
const topic = 'mokapi.shop.products'

// The message log of one cluster, of all clusters or of one topic.
async function mountMessages(place: 'cluster' | 'all' | 'topic' = 'cluster', query = '') {
  const service = api.clusters[0] as unknown as KafkaService
  const serviceName = encodeURIComponent(service.name)
  const props = { all: {}, cluster: { service }, topic: { service, addressName: topic } }[place]
  const path = { all: '/kafka/log/x', cluster: `/kafka/log/${serviceName}`, topic: `/kafka/service/${serviceName}/topics/${topic}` }[place]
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
    expect(rows().flatMap(r => [...r.querySelectorAll('.log-reason')])).toHaveLength(1)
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

  it('counts the failed messages and leaves only them with Only failed', async () => {
    const { messages, rows } = await mountMessages()
    const onlyFailed = messages.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 1')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([newId(9)])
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
    expect(rows()).toHaveLength(13)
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
