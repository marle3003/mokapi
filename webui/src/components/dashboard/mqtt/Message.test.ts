import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { region, text } from '@/test-support/dom-queries'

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
