import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MockEvent } from '@/test-support/dashboard-api'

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

async function mountRequest(event: MockEvent) {
  return mountForTail(Request, { name: 'httpRequest', params: { id: 'e1' } }, [event])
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
