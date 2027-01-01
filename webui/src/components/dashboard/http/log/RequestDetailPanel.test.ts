import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, openTab, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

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

// POST of the overridden operation: the override of the mock was applied to the first request, and
// not to the second one, because a handler started a stream
const overridden = '0e000020-0000-4000-8000-000000000002'
const overrideSkipped = '0e000010-0000-4000-8000-000000000001'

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

  it('shows the parameters and body of the request in Request, the headers of both in Headers', async () => {
    const panel = await mountPanel(booksPost)

    await openTab(panel, 'Request')
    expect(selectedTab(panel)).toEqual(['Request'])
    expect(text(content(panel))).toContain('dryRun')
    expect(text(content(panel))).toContain('Andrew Hunt')

    await openTab(panel, 'Headers')
    expect(selectedTab(panel)).toEqual(['Headers'])
    for (const header of ['Accept', 'X-Trace', 'Location', '/books/42', 'X-Request-Id']) {
      expect(text(content(panel))).toContain(header)
    }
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

    it('puts the override between the handler and the response, with its changes and no diff', async () => {
      const panel = await mountPanel(overridden)
      await openTab(panel, 'Trace')

      expect(steps(panel)).toHaveLength(8)
      expect(steps(panel)[5].getAttribute('data-kind')).toBe('handler')
      expect(steps(panel)[5].textContent).toContain('Handler')
      const override = steps(panel)[6]
      expect(override.getAttribute('data-kind')).toBe('override')
      expect(override.textContent).toContain('Override')
      expect(override.textContent).toContain('503 after 2000 ms')
      expect([...override.querySelectorAll('ul.changes li')].map(li => li.textContent?.trim())).toEqual(['statusCode 404 → 503', 'data: 1 change'])
      expect(override.querySelector('[aria-label="Response changes"]')).toBeNull()
      expect(steps(panel)[7].getAttribute('data-kind')).toBe('response')
    })

    it('links the operation', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      expect(selectedTab(panel)).toEqual(['Trace'])
      expect(text(steps(panel)[0].querySelector('a'))).toBe('POST /books')
    })

    it('lists the changes of a handler', async () => {
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Trace')

      const handler = handlerStep(panel, 'addBook')
      // the sixth step, as in the list of the trace
      expect(steps(panel)[5].querySelector('.summary')?.textContent).toContain('"addBook"')
      expect(handler.textContent).toContain('3 ms')
      const changes = [...handler.querySelectorAll('ul.changes li')].map(li => li.textContent?.replace(/\s+/g, ' ').trim())
      expect(changes).toEqual([
        'statusCode 200 → 201',
        'headers.Location + "/books/42"',
        'data: 3 changes',
      ])
      // a summary instead of a diff, in the whole tab
      expect(content(panel).querySelector('.diff')).toBeNull()
      expect(handler.textContent).not.toContain('data.title')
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
        '2 Request invalid: 2 validation errors → 500',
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
        expect(steps(panel)[6].textContent).toContain('"cors"')
        expect(steps(panel)[8].textContent).toContain('"audit"')
        expect(group(panel, '6-8').querySelector('button')?.textContent?.trim()).toBe('Hide')
        expect(group(panel, '6-8').querySelector('button')?.getAttribute('aria-expanded')).toBe('true')
        expect(group(panel, '6-8').querySelector('button')?.getAttribute('aria-label')).toBe('Hide 3 handlers without changes')
        expect(group(panel, '10-11').querySelector('button')?.getAttribute('aria-expanded')).toBe('false')
        expect(group(panel, '10-11').querySelector('button')?.getAttribute('aria-label')).toBe('Show 2 handlers without changes')

        ;(group(panel, '6-8').querySelector('button') as HTMLElement).click()
        await flushPromises()

        expect(numbers(panel)).toEqual(['1', '2', '3', '4', '5', '6-8', '9', '10-11', '12', '13', '14'])
        expect(group(panel, '6-8').querySelector('button')?.getAttribute('aria-expanded')).toBe('false')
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
      const buttonNamed = (name: string) => [...handler.querySelectorAll('button')].find(b => text(b) === name)
      expect(handler.querySelector('button')?.textContent).toContain('Show request/response')
      expect(buttonNamed('request')).toBeUndefined()
      expect(handler.querySelector('pre')).toBeNull()

      ;(handler.querySelector('button') as HTMLElement).click()
      await flushPromises()

      expect(handler.querySelector('button')?.textContent).toContain('Hide request/response')
      expect(buttonNamed('request')).toBeDefined()
      expect(buttonNamed('response')).toBeDefined()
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

describe('http RequestDetailPanel summary', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    RequestDetailPanel = (await import('./RequestDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  const newPetCall = 'ee000001-0000-4000-8000-000000000001'
  const scriptError = 'a5348a42-b69d-409f-8698-044d2ba845a3'

  type Patch = (event: { traits: Record<string, string>, data: Partial<HttpEventData> & { request: HttpEventRequest }, failure?: EventFailure }) => void

  // the mock data with one event changed, for cases the mock doesn't have
  function serve(id: string, patch: Patch) {
    api.stubDashboardFetch(api.events.map(event => {
      if (event.id !== id) {
        return event
      }
      const copy = JSON.parse(JSON.stringify(event))
      patch(copy)
      return copy
    }))
  }

  const facts = (panel: Awaited<ReturnType<typeof mountPanel>>) =>
    [...panel.element.querySelectorAll('.request-facts > *')].map(e => e.textContent?.trim())
  const why = (panel: Awaited<ReturnType<typeof mountPanel>>) => panel.element.querySelector('.problem-why')
  // the term and value of each entry below the result
  const links = (panel: Awaited<ReturnType<typeof mountPanel>>) => Object.fromEntries(
    [...panel.element.querySelectorAll('dl > div')].map(div => [
      div.querySelector('dt')!.textContent!.trim(),
      div.querySelector('dd')!.textContent!.replace(/\s+/g, ' ').trim(),
    ]))

  it('leads with method and URL, then status, duration, size, time and client IP', async () => {
    const panel = await mountPanel(booksPost)

    expect(panel.get('h3').text().replace(/\s+/g, ' ')).toBe('POST http://127.0.0.1:18080/books')
    const [status, duration, size, time, client] = facts(panel)
    expect([status, duration, size, client]).toEqual(['201 Created', '48 ms', '44 B', 'from 10.0.0.5'])
    expect(time).toMatch(/^02-14 \d\d:\d\d:\d\d$/)
  })

  it('says how a successful response came about', async () => {
    const panel = await mountPanel(booksPost)

    expect(why(panel)).toBeNull()
    expect(panel.get('.request-how').text()).toBe('books.js · "addBook" set the status 201.')
  })

  it('leaves out the sentence for a request without a trace', async () => {
    const panel = await mountPanel(booksGet)

    expect(why(panel)).toBeNull()
    expect(panel.find('.request-how').exists()).toBe(false)
  })

  it('shows status and reason of a failed request in a box, without repeating the status above', async () => {
    const panel = await mountPanel(booksInvalid)

    expect(why(panel)!.querySelector('strong')!.textContent).toBe('500 Internal Server Error')
    expect(why(panel)!.querySelector('p')!.textContent).toBe('2 validation errors in the request body')
    expect(why(panel)!.classList).toContain('error')
    expect(facts(panel)[0]).toBe('15 ms')
    expect(panel.find('.request-how').exists()).toBe(false)
  })

  it('shows the status the client got beside a script error, without a color', async () => {
    const panel = await mountPanel(scriptError)

    expect(why(panel)!.querySelector('strong')!.textContent).toBe('Script error')
    expect(why(panel)!.querySelector('p')!.textContent).toBe('An example script error message')
    const status = panel.element.querySelector('.request-facts > *')!
    expect(status.textContent).toBe('201 Created')
    expect(status.classList).not.toContain('error')
  })

  it('colors the status of a 4xx that is no failure', async () => {
    const panel = await mountPanel('dd000002-0000-4000-8000-000000000002')

    expect(why(panel)).toBeNull()
    expect(panel.element.querySelector('.request-facts > *')!.classList).toContain('warning')
  })

  it('links operation and API', async () => {
    const panel = await mountPanel(booksPost)

    expect(links(panel)).toEqual({ Operation: 'POST /books', API: 'Books API' })
    expect(panel.findAll('dl a').map(a => [a.text(), a.attributes('href')])).toEqual([
      ['POST /books', '/http/services/Books%20API/paths/books/post'],
      ['Books API', '/http/services/Books%20API'],
    ])
    expect(panel.text()).not.toContain('Specification')
  })

  it('says that no operation matches and links to the paths of the API', async () => {
    serve(booksGet, event => {
      delete event.traits.path
      delete event.traits.method
    })
    const panel = await mountPanel(booksGet)

    expect(links(panel)).toEqual({ Operation: 'none matches, see all paths', API: 'Books API' })
    const paths = panel.findAll('a').find(a => a.text() === 'all paths')!
    expect(paths.attributes('href')).toBe('/http/services/Books%20API')
    expect(panel.findAll('a').find(a => a.text() === 'Books API')).toBeDefined()
    expect(panel.findAll('a').filter(a => a.text().startsWith('GET'))).toEqual([])
    expect(panel.text()).not.toContain('Specification')
  })

  it('has no API link for a request without an API', async () => {
    serve(booksGet, event => {
      delete event.traits.name
      delete event.traits.path
    })
    const panel = await mountPanel(booksGet)

    expect(links(panel)).toEqual({})
  })

  it('shows the override and that the operation is deprecated', async () => {
    serve(overridden, event => {
      event.data.deprecated = true
    })
    const panel = await mountPanel(overridden)

    expect(panel.get('[data-testid="override"]').text()).toBe('503 after 2000 ms')
    expect(links(panel).Warning).toBe('Deprecated')
  })

  it('shows that the override was not applied, because a handler started a stream', async () => {
    const panel = await mountPanel(overrideSkipped)

    expect(panel.get('[data-testid="override"]').text()).toBe('not applied: a handler started a stream')
  })

  it('shows webhook and script of a webhook call, and no client IP', async () => {
    const panel = await mountPanel(newPetCall)

    expect(Object.keys(links(panel))).toEqual(['Webhook', 'Script'])
    expect(links(panel).Webhook).toBe('POST newPet')
    expect(facts(panel).some(f => f?.startsWith('from'))).toBe(false)
  })

  describe('tab', () => {
    // rejected for something else than its data, e.g. a missing API key
    const rejectedWithBody = () => serve(booksInvalid, event => {
      delete event.data.validationErrors
    })

    it('opens on Request for a rejected request with a body', async () => {
      rejectedWithBody()
      const panel = await mountPanel(booksInvalid)

      expect(selectedTab(panel)).toEqual(['Request'])
    })

    it('opens on Response for a rejected request without a body', async () => {
      serve(booksInvalid, event => {
        delete event.data.validationErrors
        delete event.data.request.body
      })
      const panel = await mountPanel(booksInvalid)

      expect(selectedTab(panel)).toEqual(['Response'])
    })

    it('keeps the picked tab for the next requests', async () => {
      rejectedWithBody()
      const panel = await mountPanel(booksPost)
      await openTab(panel, 'Headers')

      await panel.setProps({ requestId: booksInvalid })
      await flushPromises()

      expect(selectedTab(panel)).toEqual(['Headers'])
      expect(panel.emitted('update:pickedTab')).toEqual([['Headers']])
    })

    it('opens on the tab the log hands in', async () => {
      const { wrapper } = await api.mountAt(RequestDetailPanel, { requestId: booksPost, pickedTab: 'Trace' }, '/http/log/Books API')

      expect(selectedTab(wrapper)).toEqual(['Trace'])
    })

    it('does not keep a picked tab the request does not have', async () => {
      const { wrapper } = await api.mountAt(RequestDetailPanel, { requestId: booksGet, pickedTab: 'Trace' }, '/http/log/Books API')

      expect(selectedTab(wrapper)).toEqual(['Response'])
    })
  })

  describe('Errors', () => {
    const petQuery = 'c0ffee00-0000-4000-8000-000000000002'
    const violation = (path: string): ValidationError => ({ location: 'request.body', path, keyword: 'type', message: 'wrong' })
    const errorsTab = (panel: Awaited<ReturnType<typeof mountPanel>>) => panel.findAll('[role="tab"]').find(tab => tab.text().startsWith('Errors'))
    const tables = (panel: Awaited<ReturnType<typeof mountPanel>>) => [...content(panel).querySelectorAll('table')]

    it('is the last tab with the number of violations, and opens first', async () => {
      const panel = await mountPanel(booksInvalid)

      expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers', 'Trace', 'Errors 2'])
      expect(selectedTab(panel)).toEqual(['Errors 2'])
      expect(tables(panel).map(t => t.getAttribute('aria-label'))).toEqual(['Validation errors, Request body'])
      expect(tableRows(tables(panel)[0]).map(row => row[0])).toEqual(['/year', '/ whole document'])
    })

    it('is missing without violations', async () => {
      const panel = await mountPanel(booksPost)

      expect(errorsTab(panel)).toBeUndefined()
    })

    it('is missing for a failure that is not about the data, like 404', async () => {
      serve(booksGet, event => {
        event.failure = { status: '404 Not Found', reason: 'no matching endpoint found' }
      })
      const panel = await mountPanel(booksGet)

      expect(errorsTab(panel)).toBeUndefined()
      expect(why(panel)!.querySelector('p')!.textContent).toBe('no matching endpoint found')
    })

    it('has a table per parameter, and the box only the number', async () => {
      api.stubDashboardFetch([...api.events, ...api.eventsById])
      const panel = await mountPanel(petQuery)

      expect(why(panel)!.querySelector('p')!.textContent).toBe('2 validation errors')
      expect(tables(panel).map(t => t.getAttribute('aria-label')))
        .toEqual(['Validation errors, Query parameter status', 'Validation errors, Query parameter limit'])
    })

    it('names the response body in the box', async () => {
      serve(booksInvalid, event => {
        event.data.validationErrors = [{ ...violation('/id'), location: 'response.body' }]
      })
      const panel = await mountPanel(booksInvalid)

      expect(why(panel)!.querySelector('p')!.textContent).toBe('1 validation error in the response body')
    })

    it('shows 99+ and the full number for a cut list', async () => {
      serve(booksInvalid, event => {
        event.data.validationErrors = [violation('/0'), violation('/1')]
        event.data.validationErrorCount = 5000
      })
      const panel = await mountPanel(booksInvalid)

      expect(selectedTab(panel)).toEqual(['Errors 99+'])
      expect(why(panel)!.querySelector('p')!.textContent).toBe('5000 validation errors in the request body')
      expect(text(content(panel))).toContain('4998 more are not recorded.')
    })

    it('is left for the tab the user picked, also for the next request with violations', async () => {
      const panel = await mountPanel(booksInvalid)
      await openTab(panel, 'Request')

      await panel.setProps({ requestId: booksPost })
      await flushPromises()
      await panel.setProps({ requestId: booksInvalid })
      await flushPromises()

      expect(selectedTab(panel)).toEqual(['Request'])
    })

    it('is not kept by a request without violations when it was picked', async () => {
      const panel = await mountPanel(booksInvalid)
      await openTab(panel, 'Errors 2')

      await panel.setProps({ requestId: booksPost })
      await flushPromises()

      expect(selectedTab(panel)).toEqual(['Response'])
    })
  })

  describe('Newer and Older', () => {
    const button = (panel: Awaited<ReturnType<typeof mountPanel>>, name: string) =>
      panel.findAll('button').find(b => b.text() === name)

    it('are left out if the log has no neighbours', async () => {
      const panel = await mountPanel(booksPost)

      expect(button(panel, 'Newer')).toBeUndefined()
      expect(button(panel, 'Older')).toBeUndefined()
    })

    it('tell the log to step to the neighbour', async () => {
      const { wrapper } = await api.mountAt(RequestDetailPanel,
        { requestId: booksPost, neighbours: { newer: false, older: true } }, '/http/log/Books API')

      await button(wrapper, 'Newer')!.trigger('click')
      await button(wrapper, 'Older')!.trigger('click')

      expect(wrapper.emitted('neighbour')).toEqual([['older']])
    })
  })
})

describe('http RequestDetailPanel load state', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    RequestDetailPanel = (await import('./RequestDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  const eventUrl = (url: URL) => url.pathname === `/api/events/${booksPost}`
  const tryAgain = (panel: Awaited<ReturnType<typeof mountPanel>>) => panel.findAll('button').find(b => b.text() === 'Try again')

  it('says that the request could not be loaded, with the reason of Mokapi, if the answer is a 500', async () => {
    answerBefore(url => eventUrl(url) ? new Response('the event is broken', { status: 500 }) : undefined)

    const panel = await mountPanel(booksPost)

    const alert = panel.get('[role="alert"]')
    expect(alert.get('h3').text()).toBe('HTTP request could not be loaded')
    expect(alert.text()).toContain('the event is broken')
    expect(panel.text()).not.toContain('not found')
    expect(tabNames(panel)).toEqual([])
  })

  it('loads the request again with Try again', async () => {
    let failing = true
    answerBefore(url => failing && eventUrl(url) ? new Response('the event is broken', { status: 500 }) : undefined)
    const panel = await mountPanel(booksPost)

    failing = false
    await tryAgain(panel)!.trigger('click')
    await flushPromises()

    expect(panel.find('[role="alert"]').exists()).toBe(false)
    expect(tabNames(panel)).toEqual(['Response', 'Request', 'Headers', 'Trace'])
  })

  it('leaves out Full details, which would fail too, and keeps Newer and Older', async () => {
    answerBefore(url => eventUrl(url) ? new Response('the event is broken', { status: 500 }) : undefined)

    const { wrapper } = await api.mountAt(RequestDetailPanel,
      { requestId: booksPost, neighbours: { newer: true, older: true } }, '/http/log/Books API')

    expect(wrapper.text()).not.toContain('Full details')
    expect(wrapper.findAll('button').map(b => b.text())).toEqual(expect.arrayContaining(['Newer', 'Older']))
  })

  it('says that the request is not found, with the note on the event store, if the answer is a 404', async () => {
    const panel = await mountPanel('00000000-0000-4000-8000-000000000000')

    expect(panel.get('h2').text()).toBe('HTTP request not found')
    expect(panel.text()).toContain('Mokapi keeps only the latest events')
    expect(panel.find('[role="alert"]').exists()).toBe(false)
    expect(tryAgain(panel)).toBeUndefined()
  })
})
