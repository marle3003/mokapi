import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, openTab, selectedTab, tabNames } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the response body is shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let RequestDetailPanel: typeof import('./RequestDetailPanel.vue').default

// the streamed response and a plain response of the mock dashboard API (e2e/mocks/http.ts)
const chatStream = 'ff000001-0000-4000-8000-000000000001'
const logsStream = 'ff000002-0000-4000-8000-000000000002'
const booksPost = 'dd000011-0000-4000-8000-000000000011'
// POST /books answered 400 because of a parameter, GET /books without a trace
const booksInvalid = 'dd000007-0000-4000-8000-000000000007'
const booksGet = 'dd000012-0000-4000-8000-000000000012'
// POST /books with handlers without changes: groups at steps 6-8 and 10-11
const booksIdle = 'dd000004-0000-4000-8000-000000000004'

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

    expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers', 'Trace'])
    expect(content(panel).querySelector('pre')?.textContent).toContain('"title": "The Pragmatic Programmer"')
  })

  describe('Trace', () => {
    const steps = (panel: Awaited<ReturnType<typeof mountPanel>>) => [...content(panel).querySelectorAll('ol > li')]
    // number, title and the parts of the summary, separated like the layout separates them
    const stepTexts = (panel: Awaited<ReturnType<typeof mountPanel>>) => steps(panel).map(li =>
      [li.querySelector('.number'), ...li.querySelector('.summary')!.children].map(e => e?.textContent?.replace(/\s+/g, ' ').trim()).join(' '))
    const handlerStep = (panel: Awaited<ReturnType<typeof mountPanel>>, name: string) =>
      steps(panel).find(li => li.getAttribute('data-kind') === 'handler' && li.textContent?.includes(name))!

    it('opens on Response and shows no Trace tab for a request without a trace', async () => {
      const withTrace = await mountPanel(booksPost)
      expect(selectedTab(withTrace)).toEqual(['Response'])

      const withoutTrace = await mountPanel(booksGet)
      expect(tabNames(withoutTrace)).toEqual(['Response', 'Request', 'Headers'])
    })

    it('lists the steps in order, numbered', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      const texts = stepTexts(panel)
      expect(texts).toHaveLength(9)
      expect(texts[0]).toBe('1 Operation POST /books operationId addBook')
      expect(texts[1]).toBe('2 Request valid · path - · query dryRun=false · 2 headers · body application/json')
      expect(texts[2]).toContain('3 Status 201 · first 2xx response in the spec')
      expect(texts[3]).toContain('4 Content type application/json · Accept "application/json", matched "application/json"')
      expect(texts[4]).toContain('5 Data example "classic" (random, 1 of 3)')
      expect(texts[8]).toContain('9 Response spec response "201" · content type negotiated · body from data')
    })

    it('links the operation', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      expect(steps(panel)[0].querySelector('a')).not.toBeNull()
    })

    it('lists the changes of a handler', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      const handler = handlerStep(panel, 'addBook')
      expect(handler.textContent).toContain('3 ms')
      const changes = [...handler.querySelectorAll('ul.changes li')].map(li => li.textContent?.replace(/\s+/g, ' ').trim())
      expect(changes).toEqual([
        'statusCode 200 → 201',
        'headers.Location + "/books/42"',
        'data: 3 changes',
      ])
      expect(handler.querySelector('.diff')).toBeNull()
      expect(handler.textContent).toContain('book 42 created')
    })

    it('says "no changes" for a handler that changed nothing', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      const handler = handlerStep(panel, 'audit')
      expect(handler.textContent).toContain('no changes')
      expect(handler.querySelector('button')).toBeNull()
    })

    it('counts the changes that are not listed with the data changes, and says "stopped propagation"', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      const handler = handlerStep(panel, 'cors')
      expect([...handler.querySelectorAll('ul.changes li')].map(li => li.textContent?.trim())).toEqual(['data: 64 changes'])
      expect(handler.textContent).not.toContain('more')
      expect(handler.textContent).toContain('stopped propagation')
    })

    it('ends the trace with the failing step and the status of the response', async () => {
      const panel = await mountPanel(booksInvalid)
      await openTab(panel, 'Trace')

      expect(stepTexts(panel)).toEqual([
        '1 Operation POST /books operationId addBook',
        '2 Request invalid: parameter dryRun: expected boolean, got "maybe" → 400',
      ])
      expect(steps(panel)[1].querySelector('.text-danger')).not.toBeNull()
    })

    describe('handlers without changes', () => {
      const group = (panel: Awaited<ReturnType<typeof mountPanel>>, range: string) =>
        steps(panel).find(li => li.getAttribute('data-kind') === 'unchanged-handlers' && li.querySelector('.number')?.textContent === range)!
      const numbers = (panel: Awaited<ReturnType<typeof mountPanel>>) => steps(panel).map(li => li.querySelector('.number')?.textContent)

      it('shows a run as one collapsed row, a single handler stays a row', async () => {
        const panel = await mountPanel(booksIdle)
        await openTab(panel, 'Trace')

        expect(numbers(panel)).toEqual(['1', '2', '3', '4', '5', '6-8', '9', '10-11', '12', '13', '14'])
        expect(stepTexts(panel)[5]).toBe('6-8 Handler 3 without changes Show')
        const button = group(panel, '6-8').querySelector('button')!
        expect(button.getAttribute('aria-expanded')).toBe('false')
        expect(button.getAttribute('aria-label')).toBe('Show 3 handlers without changes')
        expect(handlerStep(panel, 'compression').textContent).toContain('no changes')
      })

      it('lists the handlers of a group with their own numbers on Show, Hide collapses it again', async () => {
        const panel = await mountPanel(booksIdle)
        await openTab(panel, 'Trace')

        ;(group(panel, '6-8').querySelector('button') as HTMLElement).click()
        await flushPromises()

        expect(numbers(panel)).toEqual(['1', '2', '3', '4', '5', '6-8', '6', '7', '8', '9', '10-11', '12', '13', '14'])
        expect(group(panel, '6-8').querySelector('button')?.textContent?.trim()).toBe('Hide')
        expect(group(panel, '6-8').querySelector('button')?.getAttribute('aria-expanded')).toBe('true')
        expect(group(panel, '10-11').querySelector('button')?.getAttribute('aria-expanded')).toBe('false')

        ;(group(panel, '6-8').querySelector('button') as HTMLElement).click()
        await flushPromises()

        expect(numbers(panel)).toEqual(['1', '2', '3', '4', '5', '6-8', '9', '10-11', '12', '13', '14'])
      })

      it('sums up the changes of a handler with changes next to a group', async () => {
        const panel = await mountPanel(booksIdle)
        await openTab(panel, 'Trace')

        const changes = [...handlerStep(panel, 'status').querySelectorAll('ul.changes li')].map(li => li.textContent?.replace(/\s+/g, ' ').trim())
        expect(changes).toEqual(['statusCode 200 → 201'])
      })
    })

    it('shows the request and response of a handler on demand', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')
      const handler = handlerStep(panel, 'addBook')
      expect(handler.querySelector('pre')).toBeNull()

      ;(handler.querySelector('button') as HTMLElement).click()
      await flushPromises()

      expect(handler.querySelector('button')?.textContent).toContain('Hide request/response')
      const sources = [...handler.querySelectorAll('pre')].map(pre => pre.textContent)
      expect(sources).toHaveLength(2)
      expect(sources[0]).toContain('"title": "The Pragmatic Programmer"')
      expect(sources[1]).toContain('"Location": "/books/42"')

      ;(handler.querySelector('button') as HTMLElement).click()
      await flushPromises()
      expect(handler.querySelector('pre')).toBeNull()
    })
  })
})
