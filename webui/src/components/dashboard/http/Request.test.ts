import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MockEvent } from '@/test-support/dashboard-api'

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

    const response = view.get('section[aria-labelledby="response"]')
    expect(response.text()).toContain('No response was received.')
    expect(view.text()).toContain('connection refused')
    expect(view.text()).not.toContain('Client IP')
  })

  it('leaves out path and method of a request that matched no operation', async () => {
    const view = await mountRequest(httpEvent({ name: 'Swagger Petstore' }))

    expect(tailTexts(view)).toEqual(['Swagger Petstore', 'Request'])
  })

  it('shows only Request without a service name', async () => {
    const view = await mountRequest(httpEvent({}))

    expect(tailTexts(view)).toEqual(['Request'])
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

    const response = view.get('section[aria-labelledby="response"]')
    expect(response.findAll('[role="tab"]').map(t => t.text())).toEqual(['Events', 'Raw'])
    expect(response.findAll('table[aria-label="Events"] tbody tr')).toHaveLength(3)
    expect(response.text()).toContain('+102 ms')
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

    expect(view.text()).toContain('open')
    expect(view.text()).not.toContain('[ms]')
    expect(view.get('section[aria-labelledby="response"]').findAll('table[aria-label="Events"] tbody tr')).toHaveLength(1)
  })

  it('shows the body of a response without events as before', async () => {
    const event = httpEvent({ name: 'Swagger Petstore', path: '/pet', method: 'GET' })
    event.data = { ...event.data, response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, size: 9, body: '{"id":42}' } }
    const view = await mountRequest(event)

    const response = view.get('section[aria-labelledby="response"]')
    expect(response.find('[role="tab"]').exists()).toBe(false)
    expect(response.get('pre').element.textContent).toBe('{\n  "id": 42\n}')
  })
})
