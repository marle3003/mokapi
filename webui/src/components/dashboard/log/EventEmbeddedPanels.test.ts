import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadTimelineDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/timeline-dashboard-api')
let EventPanel: typeof import('./EventPanel.vue').default

const service = 'WebSocket Chat API'

// The Timeline and the search give every panel the attribute `embedded`. It reaches the shell of the panel (`LogDetailPanel`) only while the
// shell is the single root node of the panel: a second root node drops it without a word. The panels here are the real ones.
describe('the panels of an event', () => {
  beforeEach(async () => {
    api = await loadTimelineDashboard()
    EventPanel = (await import('./EventPanel.vue')).default
  })

  afterEach(resetDashboard)

  it.each([
    [{ namespace: 'http', type: 'request' }],
    [{ namespace: 'kafka', type: 'message' }],
    [{ namespace: 'kafka', type: 'request' }],
    [{ namespace: 'mqtt', type: 'message' }],
    [{ namespace: 'mqtt', type: 'request' }],
    [{ namespace: 'websocket', type: 'message' }],
    [{ namespace: 'websocket', type: 'connection' }],
    [{ namespace: 'ldap', operation: 'search' }],
    [{ namespace: 'mail' }],
    [{ namespace: 'job' }],
  ])('are embedded and hide Full details when the event is %j', async (traits) => {
    // the panel of a connection needs its service
    answerBefore(url => url.pathname.startsWith('/api/services/websocket/')
      ? new Response(JSON.stringify({ name: service }), { headers: { 'content-type': 'application/json' } }) : undefined)
    const event = { id: 'gone', time: '2026-02-14T10:00:00Z', traits: { name: service, ...traits }, data: {} } as unknown as ServiceEvent

    const { wrapper } = await api.mountAt(EventPanel, { event, embedded: true, hideFullDetails: true })

    const panels = wrapper.element.parentElement!.querySelectorAll('.log-detail-panel')
    expect(panels).toHaveLength(1)
    expect(panels[0].classList.contains('is-embedded')).toBe(true)
    // the search has its own Open as tab. By name, the graph of the test is loaded again for every test.
    expect(wrapper.findComponent({ name: 'LogDetailPanel' }).props('hideFullDetails')).toBe(true)
  })
})
