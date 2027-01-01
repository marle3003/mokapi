import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { VueWrapper } from '@vue/test-utils'
import { answerBefore, type MockEvent } from '@/test-support/dashboard-api'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { flushPromises } from '@vue/test-utils'
import { hasElementWithText } from '@/test-support/dom-queries'

// the response body is shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let mountForTail: typeof import('@/test-support/breadcrumb-host').mountForTail
let tailTexts: typeof import('@/test-support/breadcrumb-host').tailTexts
let tailOf: typeof import('@/test-support/breadcrumb-host').tailOf
let Request: typeof import('./Request.vue').default

function httpEvent(traits: Record<string, string>): MockEvent {
  return {
    id: 'e1',
    traits: { namespace: 'http', ...traits },
    time: '2023-02-14T10:00:00.000000+01:00',
    data: {
      request: { method: 'GET', url: 'http://localhost/v2/pet/10' },
      response: { statusCode: 200, headers: {}, size: 0 },
      duration: 12,
      clientIP: '10.0.0.5',
    },
  } as MockEvent
}

// A part of the view by its title, like `getByRole('region', { name })`. An absent part is a wrapper that doesn't exist.
function part(view: VueWrapper, title: string) {
  return view.findAll('section').find(section => section.find(':scope > h2').exists() && section.get(':scope > h2').text() === title) ?? view.find('#no-such-part')
}

async function mountRequest(event: MockEvent, ...more: MockEvent[]) {
  return mountForTail(Request, { name: 'httpRequest', params: { id: event.id } }, [event, ...more])
}

describe('http Request breadcrumb', () => {
  beforeEach(async () => {
    vi.resetModules()
    ;({ mountForTail, tailTexts, tailOf } = await import('@/test-support/breadcrumb-host'))
    Request = (await import('./Request.vue')).default
  })

  afterEach(() => vi.unstubAllGlobals())

  it('shows the service, path, method and Request of the traits', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' }))

    expect(tailTexts(view)).toEqual(['Swagger Petstore', '/pet/{petId}', 'GET', 'Request'])
  })

  it('links the service, the path and the operation', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' }))

    const [service, path, operation] = tailOf(view)
    expect(service.to).toEqual({ name: 'httpService', params: { service: 'Swagger Petstore' } })
    expect(path.to).toEqual({ name: 'httpEndpoint', params: { service: 'Swagger Petstore', endpoint: ['pet', '{petId}'] } })
    expect(operation.to).toEqual({ name: 'httpEndpoint', params: { service: 'Swagger Petstore', endpoint: ['pet', '{petId}', 'get'] } })
  })

  it('shows the webhook crumbs of a webhook call', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' }))

    expect(tailTexts(view)).toEqual(['Swagger Petstore', 'Webhooks', 'newPet', 'POST', 'Request'])
  })

  it('shows the error and no response of a webhook call the receiver never answered', async () => {
    const event = httpEvent({ name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' })
    event.data = { request: { method: 'POST', url: 'http://127.0.0.1:18082/pets' }, duration: 1003, error: 'connection refused' }
    const view = await mountRequest(event)

    const response = part(view, 'Response')
    expect(response.text()).toContain('No response was received.')
    expect(view.text()).toContain('connection refused')
    expect(view.text()).not.toContain('Client IP')
  })

  describe('validation errors', () => {
    const rejected = (validationErrors?: ValidationError[], validationErrorCount?: number) => {
      const event = httpEvent({ name: 'Swagger Petstore', path: '/pet', method: 'POST' })
      Object.assign(event.data as object, { error: 'read request body failed', trace: [{ kind: 'request', error: 'read request body failed' }], validationErrors, validationErrorCount })
      return event
    }
    const violation: ValidationError = { location: 'request.body', path: '/name', keyword: 'type', message: 'wrong' }
    const titles = (view: VueWrapper) => view.findAll('section > h2').map(h => h.text())

    it('are the first part, titled with their number, instead of the error text', async () => {
      const view = await mountRequest(rejected([violation, violation]))

      expect(titles(view).slice(0, 2)).toEqual(['2 validation errors', 'Trace'])
      expect(part(view, '2 validation errors').find('table').attributes('aria-label')).toBe('Validation errors, Request body')
      expect(view.text()).not.toContain('read request body failed')
    })

    it('are titled with the full number of a cut list', async () => {
      const view = await mountRequest(rejected([violation], 5000))

      expect(titles(view)[0]).toBe('5000 validation errors')
    })

    it('are titled "Error" for an error without a path', async () => {
      const view = await mountRequest(rejected([{ location: 'request.body', message: 'unexpected end of JSON input' }]))

      expect(titles(view)[0]).toBe('Error')
      expect(part(view, 'Error').text()).toContain('unexpected end of JSON input')
    })

    it('have no part if the request has none', async () => {
      const view = await mountRequest(rejected())

      expect(titles(view)[0]).toBe('Trace')
    })
  })

  it('shows no Body part for a streamed request without a response', async () => {
    const event = httpEvent({ name: 'Swagger Petstore', path: '/pet', method: 'GET' })
    event.data = { request: { method: 'GET', url: 'http://localhost/pet' }, duration: 5, error: 'stream aborted' }
    const view = await mountRequest(event)

    expect(part(view, 'Response').text()).toContain('No response was received.')
    expect(part(view, 'Body').exists()).toBe(false)
  })

  it('leaves out path and method of a request that matched no operation', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore' }))

    expect(tailTexts(view)).toEqual(['Swagger Petstore', 'Request'])
  })

  it('shows only Request without a service name', async () => {
    const view = await mountRequest(httpEvent({}))

    expect(tailTexts(view)).toEqual(['Request'])
  })

  it('has no card, the header and the parts lie on the page', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' }))

    expect(view.find('.card').exists()).toBe(false)
    expect(view.find('.detail-header').exists()).toBe(true)
    expect(view.findAll('h2').map(h => h.text())).toEqual(['Request', 'Response'])
  })

  it('says that a request has no parameters and no body', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' }))

    expect(part(view, 'Request').text()).toContain('This request has no parameters and no body.')
  })

  it('shows the not found state for a request that is gone', async () => {
    const view = await mountForTail(Request, { name: 'httpRequest', params: { id: 'unknown' } })

    expect(view.text()).toContain('HTTP request not found')
  })

  it('is empty while the event is not loaded', async () => {
    const view = await mountForTail(Request, { name: 'httpRequest', params: { id: 'unknown' } })

    expect(tailTexts(view)).toEqual([])
  })
})

// the messages of a stream are events of their own, found by the id of the request event
function messagesOf(events: { traits: Record<string, string> }[], streamId: string) {
  return events.filter(e => e.traits.streamId === streamId) as MockEvent[]
}

describe('http Request response body', () => {
  beforeEach(async () => {
    vi.resetModules()
    ;({ mountForTail } = await import('@/test-support/breadcrumb-host'))
    Request = (await import('./Request.vue')).default
  })

  afterEach(() => vi.unstubAllGlobals())

  const chatStream = 'ff000001-0000-4000-8000-000000000001'
  const openFeed = 'ff000004-0000-4000-8000-000000000004'

  it('shows the events of a streamed response and the raw body as second view', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === chatStream) as MockEvent, ...messagesOf(events, chatStream))

    const body = part(view, 'Body')
    expect(body.findAll('[role="tab"]').map(t => t.text())).toEqual(['Events', 'Raw'])
    expect(body.findAll('table[aria-label="Events"] tbody tr')).toHaveLength(3)
    expect(body.text()).toContain('+102 ms')
  })

  it('keeps all columns of an SSE stream on the page of the request', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === chatStream) as MockEvent, ...messagesOf(events, chatStream))

    const headers = view.get('table[aria-label="Events"]').findAll('thead th').map(th => th.text())
    expect(headers).toEqual(['#', 'Offset', 'Event', 'Id', 'Data'])
  })

  it('shows open and the events so far for a feed that is still open', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === openFeed) as MockEvent, ...messagesOf(events, openFeed))

    expect(hasElementWithText(view.element, 'open')).toBe(true)
    expect(view.text()).not.toContain('[ms]')
    const messages = part(view, 'Body').findAll('table[aria-label="Events"] tbody tr')
    expect(messages).toHaveLength(1)
    expect(messages[0]!.text()).toContain('order created')
  })

  it('shows the stream body in a part of its own with the tabs at the top', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === chatStream) as MockEvent, ...messagesOf(events, chatStream))

    const body = part(view, 'Body')
    expect(body.exists()).toBe(true)
    expect(body.findAll('[role="tab"]').map(t => t.text())).toEqual(['Events', 'Raw'])
    expect(body.find('table[aria-label="Events"]').exists()).toBe(true)
    expect(part(view, 'Response').find('[role="tablist"]').exists()).toBe(false)
  })

  it('puts the content of the stream tabs into a tab-pane', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === chatStream) as MockEvent, ...messagesOf(events, chatStream))

    expect(part(view, 'Body').get('[role="tabpanel"]').classes()).toContain('tab-pane')
  })

  it('keeps the headers of a streamed response in the Response', async () => {
    const { events } = await import('@/test-support/http-dashboard-api')
    const view = await mountRequest(events.find(e => e.id === chatStream) as MockEvent, ...messagesOf(events, chatStream))

    expect(part(view, 'Response').text()).toContain('text/event-stream')
  })

  it('has no separate Body part for a response that is not a stream', async () => {
    const event = httpEvent({ name: 'Swagger Petstore', path: '/pet', method: 'GET' })
    event.data = { ...event.data, response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, size: 9, body: '{"id":42}' } }
    const view = await mountRequest(event)

    expect(part(view, 'Body').exists()).toBe(false)
    expect(part(view, 'Response').find('pre').exists()).toBe(true)
  })

  it('shows the body of a response without events as before', async () => {
    const event = httpEvent({ name: 'Swagger Petstore', path: '/pet', method: 'GET' })
    event.data = { ...event.data, response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, size: 9, body: '{"id":42}' } }
    const view = await mountRequest(event)

    const response = part(view, 'Response')
    expect(response.find('[role="tab"]').exists()).toBe(false)
    expect(response.get('pre').element.textContent).toBe('{\n  "id": 42\n}')
  })
})

describe('http Request trace', () => {
  const booksPost = 'dd000011-0000-4000-8000-000000000011'
  const booksGet = 'dd000012-0000-4000-8000-000000000012'

  beforeEach(async () => {
    vi.resetModules()
    ;({ mountForTail } = await import('@/test-support/breadcrumb-host'))
    Request = (await import('./Request.vue')).default
  })

  afterEach(() => vi.unstubAllGlobals())

  async function mountBooks(id: string) {
    const { events } = await import('@/test-support/http-dashboard-api')
    return mountRequest(events.find(e => e.id === id) as MockEvent)
  }

  it('shows the part Trace with the steps instead of the part Event Handlers', async () => {
    const view = await mountBooks(booksPost)

    expect(view.text()).not.toContain('Event Handlers')
    const trace = part(view, 'Trace')
    expect(trace.get('h2').text()).toBe('Trace')
    expect(trace.findAll('ol > li')).toHaveLength(9)
  })

  it('links the operation and the API in the region Info, without a Specification', async () => {
    const view = await mountBooks(booksPost)

    const info = view.get('[aria-label="Info"]')
    expect(info.findAll('a').map(a => [a.text(), a.attributes('href')])).toEqual([
      ['POST /books', '/http/services/Books%20API/paths/books/post'],
      ['Books API', '/http/services/Books%20API'],
    ])
    expect(view.text()).not.toContain('Specification')
  })

  it('shows the Trace before the Request', async () => {
    const view = await mountBooks(booksPost)

    const headings = view.findAll('h2').map(h => h.text())
    expect(headings.indexOf('Trace')).toBeLessThan(headings.indexOf('Request'))
  })

  it('shows no Trace for a request without a trace', async () => {
    const view = await mountBooks(booksGet)

    expect(part(view, 'Trace').exists()).toBe(false)
    expect(view.text()).not.toContain('Event Handlers')
  })

  it('shows the request and response of a handler on demand', async () => {
    const view = await mountBooks(booksPost)

    const handler = view.findAll('ol > li[data-kind="handler"]').find(li => li.text().includes('"addBook"'))!
    await handler.get('button').trigger('click')

    expect(handler.findAll('.accordion pre')).toHaveLength(2)
    expect(handler.findAll('button').map(b => b.text())).toEqual(expect.arrayContaining(['request', 'response']))
  })

  describe('response diff of a handler', () => {
    const handlerOf = async (name: string) => {
      const view = await mountBooks(booksPost)
      return view.findAll('ol > li[data-kind="handler"]').find(li => li.text().includes(`"${name}"`))!
    }
    const lines = (handler: Awaited<ReturnType<typeof handlerOf>>, kind: string) =>
      handler.findAll(`.diff .line.${kind}`).map(l => l.text().replace(/^[+-]/, '').trim())

    it('shows the response before and after a handler with the changed lines highlighted', async () => {
      const handler = await handlerOf('addBook')

      expect(handler.find('ul.changes').exists()).toBe(false)
      expect(lines(handler, 'removed')).toEqual([
        '"statusCode": 200,',
        '"headers": {},',
        '"title": "Untitled",',
        '"author": "Unknown",',
        // the last field has no comma anymore
        '"rating": 4.8,',
        '"draft": true',
      ])
      expect(lines(handler, 'added')).toEqual([
        '"statusCode": 201,',
        '"headers": {',
        '"Location": "/books/42"',
        '},',
        '"title": "The Pragmatic Programmer",',
        '"author": "Andrew Hunt",',
        '"rating": 4.8',
      ])
    })

    it('compares a handler with the response after the previous handler', async () => {
      const handler = await handlerOf('cors')

      // not the changes of addBook again
      expect(lines(handler, 'removed')).toEqual(['"rating": 4.8'])
      expect(lines(handler, 'added')).toEqual(['"rating": 4.8,', '"tags": [', ...Array.from({ length: 63 }, (_, i) => `"tag-${i}",`), '"tag-63"', ']'])
    })

    it('skips long runs of unchanged lines', async () => {
      const handler = await handlerOf('cors')

      expect(handler.find('.diff .skipped').text()).toBe('⋯ 15 unchanged lines')
    })

    it('shows no diff for a handler that changed nothing', async () => {
      const handler = await handlerOf('audit')

      expect(handler.find('.diff').exists()).toBe(false)
    })
  })

  describe('handlers without changes', () => {
    const booksIdle = 'dd000004-0000-4000-8000-000000000004'
    const rowTexts = (view: Awaited<ReturnType<typeof mountBooks>>) =>
      view.findAll('ol > li').map(li => [li.get('.number'), ...li.get('.summary').findAll(':scope > *')].map(e => e.text().replace(/\s+/g, ' ')).join(' '))
    const groupRow = (view: Awaited<ReturnType<typeof mountBooks>>, range: string) =>
      view.findAll('ol > li[data-kind="unchanged-handlers"]').find(li => li.get('.number').text() === range)!

    it('shows a run of handlers without changes as one collapsed row, a single one stays a row', async () => {
      const view = await mountBooks(booksIdle)

      const texts = rowTexts(view)
      expect(texts).toHaveLength(11)
      expect(texts[5]).toBe('6-8 Handler 3 without changes Show')
      expect(texts[6]).toContain('9 Handler books.js · "metrics"')
      expect(texts[7]).toBe('10-11 Handler 2 without changes Show')
      expect(texts[9]).toContain('13 Handler compression.js · "compression" · 0 ms · no changes')
      const button = groupRow(view, '6-8').get('button')
      expect(button.attributes('aria-expanded')).toBe('false')
      expect(button.attributes('aria-label')).toBe('Show 3 handlers without changes')
    })

    it('lists the handlers of a group with their own numbers on Show, Hide collapses it again', async () => {
      const view = await mountBooks(booksIdle)

      await groupRow(view, '6-8').get('button').trigger('click')

      const texts = rowTexts(view)
      expect(texts).toHaveLength(14)
      expect(texts[5]).toBe('6-8 Handler 3 without changes Hide')
      expect(texts[6]).toContain('6 Handler cors.js · "cors"')
      expect(texts[7]).toContain('7 Handler auth.js · "auth"')
      expect(texts[8]).toContain('8 Handler audit.js · "audit"')
      expect(groupRow(view, '6-8').get('button').attributes('aria-expanded')).toBe('true')
      expect(groupRow(view, '6-8').get('button').attributes('aria-label')).toBe('Hide 3 handlers without changes')
      // the other group stays as it is
      expect(groupRow(view, '10-11').get('button').attributes('aria-expanded')).toBe('false')

      await groupRow(view, '6-8').get('button').trigger('click')

      expect(rowTexts(view)).toHaveLength(11)
    })

    it('keeps the diff of a handler with changes', async () => {
      const view = await mountBooks(booksIdle)

      const handler = view.findAll('ol > li[data-kind="handler"]').find(li => li.text().includes('"status"'))!
      expect(handler.findAll('.diff .line.added').map(l => l.text().replace(/^[+-]/, '').trim())).toEqual(['"statusCode": 201,'])
      expect(handler.find('.diff').attributes('aria-label')).toBe('Response changes')
    })
  })
})

describe('http Request load state', () => {
  // POST /books of the mock dashboard API (e2e/mocks/http.ts)
  const booksPost = 'dd000011-0000-4000-8000-000000000011'
  let api: typeof import('@/test-support/http-dashboard-api')

  beforeEach(async () => {
    api = await loadHttpDashboard()
    Request = (await import('./Request.vue')).default
  })

  afterEach(resetDashboard)

  const mountView = (id: string) => api.mountAt(Request, {}, `/http/requests/${id}`).then(({ wrapper }) => wrapper)
  const eventUrl = (url: URL) => url.pathname === `/api/events/${booksPost}`

  it('says that the request could not be loaded, with the reason, if the answer is a 500', async () => {
    answerBefore(url => eventUrl(url) ? new Response('the event is broken', { status: 500 }) : undefined)

    const view = await mountView(booksPost)

    const alert = view.get('[role="alert"]')
    expect(alert.get('h3').text()).toBe('HTTP request could not be loaded')
    expect(alert.text()).toContain('the event is broken')
    expect(view.text()).not.toContain('not found')
  })

  it('shows the request after Try again', async () => {
    let failing = true
    answerBefore(url => failing && eventUrl(url) ? new Response('the event is broken', { status: 500 }) : undefined)
    const view = await mountView(booksPost)

    failing = false
    await view.findAll('button').find(b => b.text() === 'Try again')!.trigger('click')
    await flushPromises()

    expect(view.find('[role="alert"]').exists()).toBe(false)
    expect(view.text()).toContain('Response')
  })

  it('says that the request is not found, with the note on the event store, if the answer is a 404', async () => {
    const view = await mountView('00000000-0000-4000-8000-000000000000')

    expect(view.get('h3').text()).toBe('HTTP request not found')
    expect(view.text()).toContain('Mokapi keeps only the latest events')
    expect(view.find('[role="alert"]').exists()).toBe(false)
  })
})

// The webhook calls of the Petstore in the mock dashboard API (e2e/mocks/http.ts)
describe('http Request of a webhook call', () => {
  const unreachable = 'ee000002-0000-4000-8000-000000000002'
  const rejected = 'ee000003-0000-4000-8000-000000000003'
  let api: typeof import('@/test-support/http-dashboard-api')

  beforeEach(async () => {
    api = await loadHttpDashboard()
    Request = (await import('./Request.vue')).default
  })

  afterEach(resetDashboard)

  const mountCall = (id: string) => api.mountAt(Request, {}, `/http/requests/${id}`)

  it('shows the error, the script and no Client IP for a call without response', async () => {
    const { wrapper: view, router } = await mountCall(unreachable)

    expect(view.get('[data-testid="error"]').text()).toContain('connection refused')
    const script = view.findAll('a').find(a => a.text() === 'foo.json')!
    expect(script.attributes('href')).toBe(router.resolve({ name: 'config', params: { id: 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8' } }).href)
    expect(view.text()).not.toContain('Client IP')
    expect(part(view, 'Response').text()).toContain('No response was received.')
    expect(part(view, 'Request').text()).toContain('source')
  })

  it('shows the reason and the body of a response that does not match the specification', async () => {
    const { wrapper: view } = await mountCall(rejected)

    expect(view.get('[data-testid="error"]').text()).toContain('response status code 500 is not defined in the webhook petUpdated')
    expect(part(view, 'Response').text()).toContain('internal error')
  })
})
