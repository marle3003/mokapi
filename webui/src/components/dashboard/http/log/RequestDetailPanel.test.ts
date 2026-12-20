import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, openTab, tabNames } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the response body is shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let RequestDetailPanel: typeof import('./RequestDetailPanel.vue').default

// the streamed response and a plain response of the mock dashboard API (e2e/mocks/http.ts)
const chatStream = 'ff000001-0000-4000-8000-000000000001'
const booksPost = 'dd000011-0000-4000-8000-000000000011'

async function mountPanel(requestId: string) {
  const { wrapper } = await api.mountAt(RequestDetailPanel, { requestId }, '/http/log/Books API')
  return wrapper
}

describe('http RequestDetailPanel response', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    RequestDetailPanel = (await import('./RequestDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the events of a streamed response in the Response tab, the raw body as second view', async () => {
    const panel = await mountPanel(chatStream)

    expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers', 'Events', 'Raw'])
    expect(content(panel).querySelectorAll('tbody tr')).toHaveLength(3)

    await openTab(panel, 'Raw')

    expect(content(panel).querySelector('table')).toBeNull()
    expect(content(panel).querySelector('pre')?.textContent).toContain('data: [DONE]')
  })

  it('shows the body of a response without events as before', async () => {
    const panel = await mountPanel(booksPost)

    expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers'])
    expect(content(panel).querySelector('pre')?.textContent).toContain('"title": "The Pragmatic Programmer"')
  })
})
