import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive } from 'vue'

const useFetch = vi.fn()
vi.mock('./fetch', () => ({ useFetch }))

describe('dashboard backend getEvents', () => {
  beforeEach(() => {
    useFetch.mockReset()
    useFetch.mockReturnValue({ data: null, isLoading: false, close: () => {} })
  })

  async function requestedUrl(query: { order?: 'newest' | 'oldest', failed?: boolean }) {
    const { dashboard } = await import('./dashboard.backend')
    dashboard.getEvents({ labels: [{ name: 'namespace', value: 'http' }], page: 2, size: 10, ...query })
    return useFetch.mock.calls[0][0] as string
  }

  it('sends order when the query asks for one', async () => {
    expect(await requestedUrl({ order: 'oldest' })).toBe('/api/events?traits%5Bnamespace%5D=http&page=2&size=10&order=oldest')
  })

  it('leaves order out when the query has none, so other logs keep their URL', async () => {
    expect(await requestedUrl({})).toBe('/api/events?traits%5Bnamespace%5D=http&page=2&size=10')
  })

  it.each([true, false])('asks for failed=%s events only', async failed => {
    expect(await requestedUrl({ failed })).toBe(`/api/events?traits%5Bnamespace%5D=http&page=2&size=10&failed=${failed}`)
  })
})

describe('dashboard backend getEvents result', () => {
  beforeEach(() => useFetch.mockReset())

  async function hasData(response: object) {
    useFetch.mockReturnValue({ close: () => {}, ...response })
    const { dashboard } = await import('./dashboard.backend')
    return dashboard.getEvents({ labels: [], page: 1, size: 25 }).hasData.value
  }

  it('has no data while the request is running or after it failed', async () => {
    expect(await hasData({ data: null, isLoading: true })).toBe(false)
    expect(await hasData({ data: null, isLoading: false })).toBe(false)
  })

  it('has data once events arrived, also an empty list', async () => {
    expect(await hasData({ data: { items: [], total: 0 }, isLoading: false })).toBe(true)
  })
})

describe('dashboard backend getEvents failure', () => {
  beforeEach(() => useFetch.mockReset())

  it('has the error of the request until a later success clears it', async () => {
    const response = reactive({ data: null as unknown, error: null as string | null, isLoading: false, close: () => {} })
    useFetch.mockReturnValue(response)
    const { dashboard } = await import('./dashboard.backend')
    const events = dashboard.getEvents()
    expect(events.error.value).toBeNull()

    response.error = 'Error: Bad Request: invalid filter'
    await nextTick()
    expect(events.error.value).toBe('Error: Bad Request: invalid filter')

    response.error = null
    await nextTick()
    expect(events.error.value).toBeNull()
  })

  it('loads the events again on refresh', async () => {
    const refresh = vi.fn()
    useFetch.mockReturnValue({ data: null, isLoading: false, close: () => {}, refresh })
    const { dashboard } = await import('./dashboard.backend')

    dashboard.getEvents().refresh()

    expect(refresh).toHaveBeenCalledOnce()
  })
})

describe('dashboard backend after a failed reload', () => {
  beforeEach(() => useFetch.mockReset())

  // like useFetch: a failed reload empties the response
  function loadedThenFailed(data: unknown) {
    const response = reactive<{ data: unknown, isLoading: boolean, close: () => void }>({ data, isLoading: false, close: () => {} })
    useFetch.mockReturnValue(response)
    return async () => {
      response.data = null
      await nextTick()
    }
  }

  it('keeps the events it has', async () => {
    const fail = loadedThenFailed({ items: [{ id: '1' }], total: 1 })
    const { dashboard } = await import('./dashboard.backend')
    const events = dashboard.getEvents()

    await fail()

    expect(events.data.value).toEqual({ items: [{ id: '1' }], total: 1 })
  })

  it('keeps the services it has', async () => {
    const fail = loadedThenFailed([{ name: 'Shop', type: 'http' }])
    const { dashboard } = await import('./dashboard.backend')
    const { services } = dashboard.getServices()

    await fail()

    expect(services.value).toEqual([{ name: 'Shop', type: 'http' }])
  })
})

describe('dashboard backend getService', () => {
  type FakeResponse = { data: Service | null, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }
  const petstore = { name: 'Petstore', type: 'http' } as Service
  let response: FakeResponse

  beforeEach(() => {
    useFetch.mockReset()
    response = reactive({ data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
    useFetch.mockReturnValue(response)
  })

  async function getService() {
    const { dashboard } = await import('./dashboard.backend')
    return dashboard.getService('Petstore', 'http')
  }

  function succeed(service: Service) {
    response.data = service
    response.error = null
    response.status = undefined
    response.isLoading = false
  }

  function fail(status: number | undefined, error: string) {
    response.data = null
    response.error = error
    response.status = status
    response.isLoading = false
  }

  it('has neither service nor failure while the first request runs', async () => {
    const result = await getService()

    expect(result.service.value).toBeNull()
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
    expect(result.isLoading.value).toBe(true)
  })

  it('has the service once it arrived', async () => {
    const result = await getService()

    succeed(petstore)
    await nextTick()

    expect(result.service.value).toEqual(petstore)
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('is not found for a service Mokapi doesn\'t know (404), which is no error', async () => {
    const result = await getService()

    fail(404, 'Error: Not Found: not found')
    await nextTick()

    expect(result.notFound.value).toBe(true)
    expect(result.error.value).toBeNull()
    expect(result.service.value).toBeNull()
  })

  it('has the reason when the request failed', async () => {
    const result = await getService()

    fail(500, 'Error: Internal Server Error: boom')
    await nextTick()

    expect(result.error.value).toBe('Error: Internal Server Error: boom')
    expect(result.notFound.value).toBe(false)
    expect(result.service.value).toBeNull()
  })

  it('keeps the service after a failed reload and clears the failure on the next success', async () => {
    const result = await getService()
    succeed(petstore)
    await nextTick()

    fail(undefined, 'TypeError: Failed to fetch')
    await nextTick()
    expect(result.service.value).toEqual(petstore)
    expect(result.error.value).toBe('TypeError: Failed to fetch')

    succeed({ ...petstore, version: '2' } as Service)
    await nextTick()
    expect(result.service.value).toEqual({ ...petstore, version: '2' })
    expect(result.error.value).toBeNull()
  })

  it('drops the service when it is gone (404) after it was shown', async () => {
    const result = await getService()
    succeed(petstore)
    await nextTick()

    fail(404, 'Error: Not Found: not found')
    await nextTick()

    expect(result.service.value).toBeNull()
    expect(result.notFound.value).toBe(true)
  })

  it('requests the service again on refresh', async () => {
    const result = await getService()

    result.refresh()

    expect(response.refresh).toHaveBeenCalledOnce()
  })
})

describe('dashboard backend getEvent', () => {
  type FakeResponse = { data: ServiceEvent | null, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }
  const recorded = { id: 'e1', traits: { namespace: 'http' } } as unknown as ServiceEvent
  let response: FakeResponse

  beforeEach(() => {
    useFetch.mockReset()
    response = reactive({ data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
    useFetch.mockReturnValue(response)
  })

  async function getEvent() {
    const { dashboard } = await import('./dashboard.backend')
    return dashboard.getEvent('e1')
  }

  function succeed() {
    response.data = recorded
    response.error = null
    response.status = undefined
    response.isLoading = false
  }

  function fail(status: number | undefined, error: string) {
    response.data = null
    response.error = error
    response.status = status
    response.isLoading = false
  }

  it('has neither event nor failure while the first request runs', async () => {
    const result = await getEvent()

    expect(result.event.value).toBeNull()
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
    expect(result.isLoading.value).toBe(true)
  })

  it('has the event once it arrived', async () => {
    const result = await getEvent()

    succeed()
    await nextTick()

    expect(result.event.value).toEqual(recorded)
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('is not found for an event Mokapi doesn\'t have (404), which is no error', async () => {
    const result = await getEvent()

    fail(404, 'Not Found: ')
    await nextTick()

    expect(result.notFound.value).toBe(true)
    expect(result.error.value).toBeNull()
    expect(result.event.value).toBeNull()
  })

  it('has the reason when the request failed (500)', async () => {
    const result = await getEvent()

    fail(500, 'Internal Server Error: boom')
    await nextTick()

    expect(result.error.value).toBe('Internal Server Error: boom')
    expect(result.notFound.value).toBe(false)
    expect(result.event.value).toBeNull()
    expect(result.isLoading.value).toBe(false)
  })

  it('keeps the event after a failed reload and clears the failure on the next success', async () => {
    const result = await getEvent()
    succeed()
    await nextTick()

    fail(500, 'Internal Server Error: boom')
    await nextTick()
    expect(result.event.value).toEqual(recorded)
    expect(result.error.value).toBe('Internal Server Error: boom')

    succeed()
    await nextTick()
    expect(result.event.value).toEqual(recorded)
    expect(result.error.value).toBeNull()
  })

  it('drops the event when it is gone (404) after it was shown', async () => {
    const result = await getEvent()
    succeed()
    await nextTick()

    fail(404, 'Not Found: ')
    await nextTick()

    expect(result.event.value).toBeNull()
    expect(result.notFound.value).toBe(true)
  })

  it('is no longer not found once the event is back', async () => {
    const result = await getEvent()
    fail(404, 'Not Found: ')
    await nextTick()

    succeed()
    await nextTick()

    expect(result.notFound.value).toBe(false)
    expect(result.event.value).toEqual(recorded)
  })

  it('requests the event again on refresh', async () => {
    const result = await getEvent()

    result.refresh()

    expect(response.refresh).toHaveBeenCalledOnce()
  })
})
