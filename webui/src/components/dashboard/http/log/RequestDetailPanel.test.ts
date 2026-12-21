import { flushPromises } from '@vue/test-utils'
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
const logsStream = 'ff000002-0000-4000-8000-000000000002'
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

  describe('Events of a stream', () => {
    const headers = (panel: Awaited<ReturnType<typeof mountPanel>>) =>
      [...content(panel).querySelectorAll('thead th')].map(th => th.textContent?.trim())
    const rowTexts = (panel: Awaited<ReturnType<typeof mountPanel>>) =>
      [...content(panel).querySelectorAll('tbody tr')].map(tr => tr.textContent?.replace(/\s+/g, ' ').trim())

    it('has only the columns Event and Data for SSE, because the panel is narrow', async () => {
      const panel = await mountPanel(chatStream)

      expect(headers(panel)).toEqual(['Event', 'Data'])
    })

    it('keeps the plain panel layout: no tab-pane, no Body card, no fixed width for Data', async () => {
      const panel = await mountPanel(chatStream)

      expect(content(panel).querySelector('[role="tabpanel"]')?.classList.contains('tab-pane')).toBe(false)
      expect(panel.element.querySelector('section[aria-label="Body"]')).toBeNull()
      const data = [...content(panel).querySelectorAll('thead th')].find(th => th.textContent?.trim() === 'Data')
      expect(data?.classList.contains('col-6')).toBe(false)
    })

    it('shows number, offset and id of an SSE message in its expanded row', async () => {
      const panel = await mountPanel(chatStream)

      // newest first: the third row is message 1 (event chunk, id 1, retry 3000)
      ;(content(panel).querySelectorAll('tbody tr')[2] as HTMLElement).click()
      await flushPromises()

      const detail = rowTexts(panel)[3]
      expect(detail).toContain('#')
      expect(detail).toContain('1')
      expect(detail).toContain('Offset')
      expect(detail).toContain('+0 ms')
      expect(detail).toContain('Id')
      expect(detail).toContain('Retry')
      expect(detail).toContain('3000')
    })

    it('leaves out the Id in the expanded row of an SSE message without id', async () => {
      const panel = await mountPanel(chatStream)

      // newest first: the first row is message 3 ([DONE], no id)
      ;(content(panel).querySelectorAll('tbody tr')[0] as HTMLElement).click()
      await flushPromises()

      const detail = rowTexts(panel)[1]
      expect(detail).toContain('Offset')
      expect(detail).not.toContain('Id')
    })

    it('has only the column Data for a stream that is not SSE', async () => {
      const panel = await mountPanel(logsStream)

      expect(headers(panel)).toEqual(['Data'])
    })

    it('shows number and offset, but no id, in the expanded row of a stream that is not SSE', async () => {
      const panel = await mountPanel(logsStream)

      // newest first: the first row is message 2 (offset 51)
      ;(content(panel).querySelectorAll('tbody tr')[0] as HTMLElement).click()
      await flushPromises()

      const detail = rowTexts(panel)[1]
      expect(detail).toContain('#')
      expect(detail).toContain('Offset')
      expect(detail).not.toContain('Id')
    })
  })

  it('shows the body of a response without events as before', async () => {
    const panel = await mountPanel(booksPost)

    expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers'])
    expect(content(panel).querySelector('pre')?.textContent).toContain('"title": "The Pragmatic Programmer"')
  })
})
