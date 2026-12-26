import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadTimelineDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/timeline-dashboard-api')
let TimelineDetailPanel: typeof import('./TimelineDetailPanel.vue').default

const service = 'WebSocket Chat API'

// The Timeline gives every panel the attribute `embedded`. It reaches the shell of the panel (`LogDetailPanel`) only while the
// shell is the single root node of the panel: a second root node drops it without a word. The panels here are the real ones.
describe('the panels of the Timeline', () => {
  beforeEach(async () => {
    api = await loadTimelineDashboard()
    TimelineDetailPanel = (await import('./TimelineDetailPanel.vue')).default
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
  ])('are embedded when the event is %j', async (traits) => {
    // the panel of a connection needs its service
    answerBefore(url => url.pathname.startsWith('/api/services/websocket/')
      ? new Response(JSON.stringify({ name: service }), { headers: { 'content-type': 'application/json' } }) : undefined)
    const event = { id: 'gone', time: '2026-02-14T10:00:00Z', traits: { name: service, ...traits }, data: {} } as unknown as ServiceEvent

    const { wrapper } = await api.mountAt(TimelineDetailPanel, { event, embedded: true })

    const panels = wrapper.element.parentElement!.querySelectorAll('.log-detail-panel')
    expect(panels).toHaveLength(1)
    expect(panels[0].classList.contains('is-embedded')).toBe(true)
  })
})
