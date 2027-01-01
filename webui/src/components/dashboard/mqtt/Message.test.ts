import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let Message: typeof import('./Message.vue').default

async function mountMessage(id: string) {
  const { wrapper } = await api.mountAt(Message, {}, { name: 'mqttMessage', params: { id } })
  // Message has more than one root node: the wrapper's element is their parent
  return wrapper.element
}

describe('Message', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    Message = (await import('./Message.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the error of a rejected message', async () => {
    api.stubDashboardFetch([api.rejected, ...api.events])

    const view = await mountMessage(api.rejected.id)

    expect(text(region(view, 'Error'))).toContain(api.rejected.data.error)
  })

  it('shows the violations of a message rejected by its schema instead of the error text', async () => {
    const view = await mountMessage('3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0b')

    const errors = region(view, '2 validation errors')
    expect(tableRows(errors.querySelector('table')!).map(cells => cells[0])).toEqual(['/temp', '/timestamp'])
    expect(labelled(view, 'Error')).toBeUndefined()
    expect(errors.compareDocumentPosition(region(view, 'Value'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  })

  it('shows the unknown topic of a rejected message in the breadcrumb without a link', async () => {
    const unknown = {
      ...api.rejectedWithoutMessage,
      traits: { ...api.rejectedWithoutMessage.traits, topic: 'home/unknown' },
      data: { ...api.rejectedWithoutMessage.data, topic: 'home/unknown' },
    }
    api.stubDashboardFetch([unknown])
    const { withBreadcrumb, tailOf, tailTexts } = await import('@/test-support/breadcrumb-host')

    const { wrapper } = await api.mountAt(withBreadcrumb(Message), {}, { name: 'mqttMessage', params: { id: unknown.id } })

    expect(tailTexts(wrapper)).toEqual([api.clusters[0].name, 'home/unknown', 'Message'])
    expect(tailOf(wrapper)[1].to).toBeUndefined()
  })
})
