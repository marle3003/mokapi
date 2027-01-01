import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, hasElementWithText, labelled, openTab, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers label is part of the panel, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaMessageDetailPanel: typeof import('./KafkaMessageDetailPanel.vue').default

const newId = (n: number) => `a0000000-0000-4000-8000-00000000000${n}`
// messages of topic mokapi.shop.products in the Kafka mock (e2e/mocks/kafka.ts)
const products0827 = '5d549ffe-97cd-477d-8db6-27ed4963c08d'
const products0828 = '670ce171-808c-4f8e-a7cd-209b008aada5'

async function mountPanel(messageId: string) {
  const { wrapper, router } = await api.mountAt(
    KafkaMessageDetailPanel,
    { messageId },
    { name: 'kafkaServiceLog', params: { service: 'Kafka World' } },
  )
  return { panel: wrapper, router }
}

describe('KafkaMessageDetailPanel', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaMessageDetailPanel = (await import('./KafkaMessageDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the key, topic with its link, offset, partition and time in the head', async () => {
    const { panel, router } = await mountPanel(newId(1))

    const head = panel.element
    expect(text(labelled(head, 'Kafka Key'))).toBe('GGOEWXXX0829')
    const topic = labelled(head, 'Kafka Topic')!
    expect(text(topic)).toBe('mokapi.shop.products')
    expect(topic.getAttribute('href')).toBe(
      router.resolve({ name: 'kafkaTopic', params: { service: 'Kafka World', topic: 'mokapi.shop.products' } }).href)
    expect(text(labelled(head, 'Offset'))).toBe('2')
    expect(text(labelled(head, 'Partition'))).toBe('0')
    expect(text(labelled(head, 'Time'))).toBe(formatDateTime('2025-03-01T10:00:00+01:00'))
  })

  it('has the sub tabs Value, Headers and Details, Value is selected', async () => {
    const { panel } = await mountPanel(products0827)

    expect(tabNames(panel)).toEqual(['Value', 'Headers', 'Details'])
    expect(selectedTab(panel)).toEqual(['Value'])
    expect(text(content(panel))).toContain("Waze Women's Short Sleeve Tee")

    await openTab(panel, 'Headers')

    expect(selectedTab(panel)).toEqual(['Headers'])
    expect(text(content(panel))).toContain('foo')
    expect(text(content(panel))).toContain('bar')

    await openTab(panel, 'Details')

    expect(selectedTab(panel)).toEqual(['Details'])
    expect(text(labelled(content(panel), 'Key Type'))).toBe('string')
    expect(text(labelled(content(panel), 'Content Type'))).toBe('application/json')
  })

  it('shows the client with its link and the Event Handlers in Details, no producer', async () => {
    const { panel, router } = await mountPanel(newId(1))

    await openTab(panel, 'Details')

    const client = labelled(content(panel), 'Client')!
    expect(text(client)).toBe('consumer-1')
    expect(client.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'kafkaClient', params: { service: 'Kafka World', clientId: 'consumer-1' } }).href)
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(true)
    expect(labelled(content(panel), 'Producer Id')).toBeUndefined()
  })

  it('shows the producer in Details, no Event Handlers', async () => {
    const { panel } = await mountPanel(products0828)

    await openTab(panel, 'Details')

    expect(text(labelled(content(panel), 'Producer Id'))).toBe('3')
    expect(text(labelled(content(panel), 'Producer Epoch'))).toBe('1')
    expect(text(labelled(content(panel), 'Sequence Number'))).toBe('1')
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(false)
  })

  it('starts with status and reason of a rejected message, then its value, without an offset', async () => {
    const error = vi.spyOn(console, 'error')
    const { panel } = await mountPanel(newId(9))

    const why = panel.get('.log-detail-panel > .problem-why')
    expect(why.get('strong').text()).toBe('Rejected')
    expect(why.get('p').text()).toBe('unknown topic mokapi.shop.payments')
    expect(panel.get('.log-detail-actions').element.nextElementSibling).toBe(why.element)
    expect(text(labelled(panel.element, 'Kafka Key'))).toBe('PAY-1001')
    expect(labelled(panel.element, 'Offset')).toBeUndefined()
    expect(text(content(panel))).toContain('"orderId":"b1b2c3d4"')
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })

  it('shows the unknown topic of a rejected message as text, there is no page to link to', async () => {
    const { panel } = await mountPanel(newId(9))

    const topic = labelled(panel.element, 'Kafka Topic')!
    expect(text(topic)).toBe('mokapi.shop.payments')
    expect(topic.closest('a') ?? topic.querySelector('a')).toBeNull()
  })

  it('links the topic of a rejected message if the topic exists', async () => {
    const accepted = api.events.find(e => e.id === newId(1))!
    api.stubDashboardFetch([{ ...accepted, data: { ...accepted.data, messageId: '', error: 'invalid message' } }])

    const { panel, router } = await mountPanel(newId(1))

    expect(labelled(panel.element, 'Kafka Topic')!.getAttribute('href')).toBe(
      router.resolve({ name: 'kafkaTopic', params: { service: 'Kafka World', topic: 'mokapi.shop.products' } }).href)
  })

  it('shows the box of a script error above an accepted message', async () => {
    const accepted = api.events.find(e => e.id === newId(1))!
    api.stubDashboardFetch([{ ...accepted, failure: { status: 'Script error', reason: 'audit is not defined' } }])

    const { panel } = await mountPanel(newId(1))

    expect(panel.get('.problem-why').text()).toContain('audit is not defined')
    expect(text(labelled(panel.element, 'Offset'))).toBe('2')
  })

  it('shows no box for an accepted message', async () => {
    const { panel } = await mountPanel(newId(1))

    expect(panel.find('.problem-why').exists()).toBe(false)
  })

  // rejected by their schema, one for the value and one for the key
  const rejectedValue = 'a0000000-0000-4000-8000-000000000010'
  const rejectedKey = 'a0000000-0000-4000-8000-000000000011'

  it('says how many errors a rejected message has in the box and opens on them', async () => {
    const { panel } = await mountPanel(rejectedValue)

    const why = panel.element.querySelector('.problem-why')!
    expect([...why.children].map(e => text(e))).toEqual(['Rejected', '2 validation errors'])
    expect(tabNames(panel)).toEqual(['Value', 'Headers', 'Details', 'Errors 2'])
    expect(selectedTab(panel)).toEqual(['Errors 2'])
    expect(tableRows(content(panel).querySelector('table')!).map(cells => cells[0])).toEqual(['/userId', '/userEmail'])
    expect(content(panel).querySelector('.validation-heading')).toBeNull()
  })

  it('names the key above its errors', async () => {
    const { panel } = await mountPanel(rejectedKey)

    expect(text(content(panel).querySelector('.validation-heading'))).toBe('Key 1 validation error')
    expect(content(panel).querySelector('table')!.getAttribute('aria-label')).toBe('Validation errors, Key')
  })

  it('names a header above its errors', async () => {
    const message = api.events.find(e => e.id === rejectedKey)!
    const validationErrors = [{ location: 'message.header.traceId', path: '', keyword: 'type', message: 'invalid type' }]
    api.stubDashboardFetch([{ ...message, data: { ...message.data, validationErrors } }])

    const { panel } = await mountPanel(rejectedKey)

    expect(text(content(panel).querySelector('.validation-heading'))).toBe('Header traceId 1 validation error')
  })

  it('keeps the tab the user picked for the next message', async () => {
    const { panel } = await mountPanel(rejectedValue)
    await openTab(panel, 'Headers')

    await panel.setProps({ messageId: rejectedKey })
    await flushPromises()

    expect(selectedTab(panel)).toEqual(['Headers'])
  })

  it('opens a valid message on its value after a rejected one', async () => {
    const { panel } = await mountPanel(rejectedValue)

    await panel.setProps({ messageId: products0827 })
    await flushPromises()

    expect(tabNames(panel)).toEqual(['Value', 'Headers', 'Details'])
    expect(selectedTab(panel)).toEqual(['Value'])
  })

  it('has no tab for a message rejected without a validation error', async () => {
    const { panel } = await mountPanel('a0000000-0000-4000-8000-000000000009')

    expect(tabNames(panel)).toEqual(['Value', 'Headers', 'Details'])
  })
})
