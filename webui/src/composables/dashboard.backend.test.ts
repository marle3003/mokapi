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
