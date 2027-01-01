import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { hasElementWithText, labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers heading comes from the full view, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/kafka-dashboard-api')
let Message: typeof import('./Message.vue').default

// The first two messages of topic mokapi.shop.products in the Kafka mock (e2e/mocks/kafka.ts).
const withoutProducer = { id: '5d549ffe-97cd-477d-8db6-27ed4963c08d', key: 'GGOEWXXX0827', offset: '0', partition: '0' }
const withProducer = { id: '670ce171-808c-4f8e-a7cd-209b008aada5', key: 'GGOEWXXX0828', offset: '1', partition: '1' }
const time = '2023-02-13T09:49:25.482366+01:00'

async function mountMessage(id: string) {
  const { wrapper } = await api.mountAt(Message, {}, { name: 'kafkaMessage', params: { id } })
  // Message has more than one root node: the wrapper's element is their parent
  const view = wrapper.element
  const label = (name: string) => text(labelled(view, name))
  return { view, label }
}

describe('Message', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    Message = (await import('./Message.vue')).default
  })

  afterEach(resetDashboard)

  function expectMeta(view: Element, label: (name: string) => string | undefined, message: typeof withoutProducer) {
    expect(label('Kafka Key')).toBe(message.key)
    expect(label('Kafka Topic')).toBe('mokapi.shop.products')
    expect(label('Type of API')).toBe('Kafka')
    expect(label('Offset')).toBe(message.offset)
    expect(label('Partition')).toBe(message.partition)
    expect(text(labelled(region(view, 'Meta'), 'Content Type'))).toBe('application/json')
    expect(label('Key Type')).toBe('string')
    expect(label('Time')).toBe(formatDateTime(time))
  }

  it('shows a message without the producer fields', async () => {
    const { view, label } = await mountMessage(withoutProducer.id)

    expectMeta(view, label, withoutProducer)
    for (const name of ['Producer Id', 'Producer Epoch', 'Sequence Number']) {
      expect(hasElementWithText(view, name), name).toBe(false)
    }
  })

  it('shows a message with Producer Id, Producer Epoch and Sequence Number', async () => {
    const { view, label } = await mountMessage(withProducer.id)

    expectMeta(view, label, withProducer)
    expect(label('Producer Id')).toBe('3')
    expect(label('Producer Epoch')).toBe('1')
    expect(label('Sequence Number')).toBe('1')
  })

  const rejected = 'a0000000-0000-4000-8000-000000000009'

  it('shows the error and the value of a rejected message, without an offset', async () => {
    const { view, label } = await mountMessage(rejected)

    expect(text(region(view, 'Error'))).toContain('unknown topic mokapi.shop.payments')
    expect(label('Kafka Key')).toBe('PAY-1001')
    expect(label('Partition')).toBe('0')
    expect(hasElementWithText(view, 'Offset')).toBe(false)
    expect(text(region(view, 'Value'))).toContain('"orderId":"b1b2c3d4"')
  })

  it('shows the violations of a message rejected by its schema instead of the error text', async () => {
    const { view } = await mountMessage('a0000000-0000-4000-8000-000000000010')

    const errors = region(view, '2 validation errors')
    expect(tableRows(errors.querySelector('table')!).map(cells => cells[0])).toEqual(['/userId', '/userEmail'])
    expect(labelled(view, 'Error')).toBeUndefined()
    expect(errors.compareDocumentPosition(region(view, 'Value'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  })

  it('titles a rejected message whose error has no position Error', async () => {
    const message = api.events.find(e => e.id === rejected)!
    api.stubDashboardFetch([{ ...message, data: { ...message.data, validationErrors: [{ message: 'unexpected end of JSON input' }] } }])

    const { view } = await mountMessage(rejected)

    expect(tableRows(region(view, 'Error').querySelector('table')!)).toEqual([['none', 'unexpected end of JSON input', '']])
  })

  it('says that a message has no headers instead of showing an empty table', async () => {
    const { view } = await mountMessage(rejected)

    expect(text(region(view, 'Headers'))).toContain('This message has no headers.')
    expect(region(view, 'Headers').querySelector('table')).toBeNull()
  })

  it('lists the headers of a message', async () => {
    const { view } = await mountMessage(withoutProducer.id)

    expect(tableRows(region(view, 'Headers').querySelector('table')!)).toEqual([['foo', 'bar'], ['bar', 'value as binary']])
  })

  // refused only when it was stored: it passed the validation of its topic, so it has a messageId
  it('shows a rejected message with messageId as its configuration says', async () => {
    const accepted = api.events.find(e => e.id === withoutProducer.id)!
    const refused = { ...accepted, data: { ...accepted.data, offset: -1, error: 'out of order sequence number' } }
    api.stubDashboardFetch([refused])

    const { view, label } = await mountMessage(refused.id)

    expect(text(region(view, 'Error'))).toContain('out of order sequence number')
    expect(label('Key Type')).toBe('string')
    expect(text(region(view, 'Value'))).toContain("Waze Women's Short Sleeve Tee")
  })

  it('shows the service, the topic and Message as breadcrumb tail', async () => {
    const { withBreadcrumb, tailOf, tailTexts } = await import('@/test-support/breadcrumb-host')
    const { wrapper } = await api.mountAt(withBreadcrumb(Message), {}, { name: 'kafkaMessage', params: { id: withoutProducer.id } })

    expect(tailTexts(wrapper)).toEqual(['Kafka World', 'mokapi.shop.products', 'Message'])
    expect(tailOf(wrapper)[1].to).toEqual({ name: 'kafkaTopic', params: { service: 'Kafka World', topic: 'mokapi.shop.products' } })
  })

  it('shows the unknown topic of a rejected message in the breadcrumb without a link', async () => {
    const { withBreadcrumb, tailOf, tailTexts } = await import('@/test-support/breadcrumb-host')
    const { wrapper } = await api.mountAt(withBreadcrumb(Message), {}, { name: 'kafkaMessage', params: { id: rejected } })

    expect(tailTexts(wrapper)).toEqual(['Kafka World', 'mokapi.shop.payments', 'Message'])
    expect(tailOf(wrapper)[1].to).toBeUndefined()
  })

  it('has no breadcrumb tail for an unknown message', async () => {
    const { withBreadcrumb, tailTexts } = await import('@/test-support/breadcrumb-host')
    const { wrapper } = await api.mountAt(withBreadcrumb(Message), {}, { name: 'kafkaMessage', params: { id: 'unknown' } })

    expect(tailTexts(wrapper)).toEqual([])
  })
})
