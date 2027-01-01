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

describe('dashboard backend getMail', () => {
  type FakeResponse = { data: unknown, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }
  const received = { service: 'Mail Testserver', data: { messageId: 'm1' } }
  let response: FakeResponse

  beforeEach(() => {
    useFetch.mockReset()
    response = reactive({ data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
    useFetch.mockReturnValue(response)
  })

  async function getMail() {
    const { dashboard } = await import('./dashboard.backend')
    return dashboard.getMail('m1')
  }

  function succeed() {
    response.data = received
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

  it('asks for the mail once, without reloading it', async () => {
    await getMail()

    expect(useFetch).toHaveBeenCalledWith('/api/services/mail/messages/m1', undefined, false)
  })

  it('has neither mail nor failure while the first request runs', async () => {
    const result = await getMail()

    expect(result.mail.value).toBeNull()
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
    expect(result.isLoading.value).toBe(true)
  })

  it('has the mail once it arrived', async () => {
    const result = await getMail()

    succeed()
    await nextTick()

    expect(result.mail.value).toEqual(received)
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('is not found for a mail Mokapi doesn\'t have (404), which is no error', async () => {
    const result = await getMail()

    fail(404, 'Not Found: ')
    await nextTick()

    expect(result.notFound.value).toBe(true)
    expect(result.error.value).toBeNull()
    expect(result.mail.value).toBeNull()
  })

  it('has the reason when the request failed (500)', async () => {
    const result = await getMail()

    fail(500, 'Internal Server Error: boom')
    await nextTick()

    expect(result.error.value).toBe('Internal Server Error: boom')
    expect(result.notFound.value).toBe(false)
    expect(result.mail.value).toBeNull()
    expect(result.isLoading.value).toBe(false)
  })

  it('requests the mail again on refresh and clears the failure on success', async () => {
    const result = await getMail()
    fail(500, 'Internal Server Error: boom')
    await nextTick()

    result.refresh()
    expect(response.refresh).toHaveBeenCalledOnce()

    succeed()
    await nextTick()
    expect(result.mail.value).toEqual(received)
    expect(result.error.value).toBeNull()
  })

  describe('when the mail is opened again', () => {
    it('asks again if the cached answer is a failure, useFetch keeps it for good', async () => {
      fail(500, 'Internal Server Error: boom')

      await getMail()

      expect(response.refresh).toHaveBeenCalledOnce()
    })

    it('does not ask again for a mail that is loaded', async () => {
      succeed()

      await getMail()

      expect(response.refresh).not.toHaveBeenCalled()
    })

    it('does not ask again while the first request runs', async () => {
      await getMail()

      expect(response.refresh).not.toHaveBeenCalled()
    })
  })
})

describe('dashboard backend requests', () => {
  beforeEach(() => {
    useFetch.mockReset()
    useFetch.mockReturnValue(reactive({ data: null, error: null, isLoading: true, refresh: vi.fn(), close: vi.fn() }))
  })

  async function backend() {
    return (await import('./dashboard.backend')).dashboard
  }

  it('asks for the app info', async () => {
    ;(await backend()).getAppInfo()

    expect(useFetch).toHaveBeenCalledWith('/api/info')
  })

  it.each<[string | undefined, string]>([[undefined, '/api/metrics'], ['http', '/api/metrics/http']])('asks for the metrics of %s', async (type, path) => {
    ;(await backend()).getMetrics(type as string)

    expect(useFetch).toHaveBeenCalledWith(path)
  })

  it('links the attachment of a mail', async () => {
    expect((await backend()).getAttachmentUrl('m1', 'foo.txt')).toBe('/api/services/mail/messages/m1/attachments/foo.txt')
  })

  it('has the jobs once they arrived', async () => {
    const jobs = (await backend()).getJobs()
    expect(useFetch).toHaveBeenCalledWith('/api/jobs')
    expect(jobs.data.value).toBeNull()

    const response = useFetch.mock.results[0].value
    response.data = [{ name: 'sync' }]
    response.isLoading = false
    await nextTick()

    expect(jobs.data.value).toEqual([{ name: 'sync' }])
    expect(jobs.isLoading.value).toBe(false)
    expect(jobs.error.value).toBeNull()
  })

  describe('failure', () => {
    function fakeResponse() {
      const response = reactive<{ data: unknown, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }>(
        { data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
      useFetch.mockReturnValue(response)
      return response
    }

    it('has the reason and the status of a failed request', async () => {
      const response = fakeResponse()
      const jobs = (await backend()).getJobs()

      response.error = 'Error: Internal Server Error: boom'
      response.status = 500
      response.isLoading = false
      await nextTick()

      expect(jobs.error.value).toBe('Error: Internal Server Error: boom')
      expect(jobs.status.value).toBe(500)
      expect(jobs.data.value).toBeNull()
    })

    it('has no status for a request that never reached Mokapi', async () => {
      const response = fakeResponse()
      const jobs = (await backend()).getJobs()

      response.error = 'TypeError: Failed to fetch'
      await nextTick()

      expect(jobs.error.value).toBe('TypeError: Failed to fetch')
      expect(jobs.status.value).toBeUndefined()
    })

    it('clears the failure with the next success', async () => {
      const response = fakeResponse()
      const jobs = (await backend()).getJobs()
      response.error = 'Error: Internal Server Error: boom'
      response.status = 500
      await nextTick()

      response.data = []
      response.error = null
      response.status = undefined
      await nextTick()

      expect(jobs.error.value).toBeNull()
      expect(jobs.status.value).toBeUndefined()
    })

    it('asks again on retry', async () => {
      const response = fakeResponse()
      const jobs = (await backend()).getJobs()

      jobs.retry()

      expect(response.refresh).toHaveBeenCalledOnce()
    })
  })
})

describe('dashboard backend configs', () => {
  type FakeResponse = { data: unknown, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }
  const file = { id: '1', url: 'file:///mocks/a.yaml' }
  let response: FakeResponse

  beforeEach(() => {
    useFetch.mockReset()
    response = reactive({ data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
    useFetch.mockReturnValue(response)
  })

  async function answer(changes: Partial<FakeResponse>) {
    Object.assign(response, changes)
    await nextTick()
  }

  async function backend() {
    return (await import('./dashboard.backend')).dashboard
  }

  it('has no list while the first request runs', async () => {
    const configs = (await backend()).getConfigs()

    expect(configs.data.value).toBeNull()
    expect(configs.isLoading.value).toBe(true)
    expect(configs.error.value).toBeNull()
  })

  // Mokapi answers null if it uses no file
  it.each([null, []])('has an empty list for the answer %j', async data => {
    const configs = (await backend()).getConfigs()

    await answer({ data, isLoading: false })

    expect(configs.data.value).toEqual([])
  })

  it('has the error of a failed request and no list', async () => {
    const configs = (await backend()).getConfigs()

    await answer({ error: 'Error: Internal Server Error: ', status: 500, isLoading: false })

    expect(configs.data.value).toBeNull()
    expect(configs.error.value).toBe('Error: Internal Server Error: ')
    expect(configs.status.value).toBe(500)
  })

  it('keeps the list after a failed reload until a success', async () => {
    const configs = (await backend()).getConfigs()
    await answer({ data: [file], isLoading: false })

    await answer({ data: null, error: 'Error: gone' })
    expect(configs.data.value).toEqual([file])
    expect(configs.error.value).toBe('Error: gone')

    await answer({ data: [file], error: null })
    expect(configs.error.value).toBeNull()
  })

  it('loads the list again on retry', async () => {
    (await backend()).getConfigs().retry()

    expect(response.refresh).toHaveBeenCalledOnce()
  })

  it('asks for the content of a file as text', async () => {
    (await backend()).getConfigData('1')

    expect(useFetch).toHaveBeenCalledWith('/api/configs/1/data', { asText: true })
  })

  it.each(['{ broken', ''])('has the content %j as it is, also after a failed reload', async content => {
    const result = (await backend()).getConfigData('1')

    await answer({ data: content, isLoading: false })
    expect(result.data.value).toBe(content)

    await answer({ data: null, error: 'Error: gone' })
    expect(result.data.value).toBe(content)
    expect(result.error.value).toBe('Error: gone')
  })

  it('tells a file that is gone by the status, until a success', async () => {
    const result = (await backend()).getConfigData('1')

    await answer({ error: 'Error: Not Found: ', status: 404, isLoading: false })
    expect(result.data.value).toBeNull()
    expect(result.status.value).toBe(404)

    await answer({ data: 'a: 1', error: null, status: undefined })
    expect(result.error.value).toBeNull()
    expect(result.status.value).toBeUndefined()
  })

  it('loads the content again on retry', async () => {
    (await backend()).getConfigData('1').retry()

    expect(response.refresh).toHaveBeenCalledOnce()
  })
})

describe('dashboard backend system', () => {
  type FakeResponse = { data: unknown, error: string | null, status?: number, isLoading: boolean, refresh: () => void, close: () => void }
  const memory = { go: { heap: 1, system: 2 } }
  let response: FakeResponse

  beforeEach(() => {
    useFetch.mockReset()
    response = reactive({ data: null, error: null, status: undefined, isLoading: true, refresh: vi.fn(), close: vi.fn() })
    useFetch.mockReturnValue(response)
  })

  async function answer(changes: Partial<FakeResponse>) {
    Object.assign(response, changes)
    await nextTick()
  }

  async function backend() {
    return (await import('./dashboard.backend')).dashboard
  }

  it.each([
    ['getSystemMemory', '/api/system/memory'],
    ['getSystemConfig', '/api/system/config'],
  ] as const)('%s asks for %s', async (method, url) => {
    (await backend())[method]()

    expect(useFetch).toHaveBeenCalledWith(url)
  })

  it('has no data while the first request runs, and the data once it arrived', async () => {
    const result = (await backend()).getSystemMemory()
    expect(result.data.value).toBeNull()
    expect(result.isLoading.value).toBe(true)

    await answer({ data: memory, isLoading: false })

    expect(result.data.value).toEqual(memory)
    expect(result.error.value).toBeNull()
  })

  it('has the error and the status of a failed request and no data', async () => {
    const result = (await backend()).getSystemConfig()

    await answer({ error: 'Error: Internal Server Error: ', status: 500, isLoading: false })

    expect(result.data.value).toBeNull()
    expect(result.error.value).toBe('Error: Internal Server Error: ')
    expect(result.status.value).toBe(500)
  })

  it('keeps the data after a failed reload until a success', async () => {
    const result = (await backend()).getSystemMemory()
    await answer({ data: memory, isLoading: false })

    await answer({ data: null, error: 'Error: gone' })
    expect(result.data.value).toEqual(memory)
    expect(result.error.value).toBe('Error: gone')

    await answer({ data: memory, error: null })
    expect(result.error.value).toBeNull()
  })

  it('loads again on retry', async () => {
    (await backend()).getSystemMemory().retry()

    expect(response.refresh).toHaveBeenCalledOnce()
  })
})


describe('dashboard backend getExample', () => {
  const schema = { format: 'application/json', schema: { type: 'object', items: undefined, deprecated: false } }
  // fresh each time: getExample() decodes the objects of the response in place
  const example = () => [{ contentType: 'application/json', value: btoa('{"foo":1}') }]

  // like useFetch: `refresh` starts a new request, the answer replaces data and error
  function exampleResponse() {
    const response = reactive<Record<string, unknown>>({ data: null, error: null, isLoading: true, refresh: vi.fn() })
    useFetch.mockReset()
    useFetch.mockReturnValue(response)
    return async (answer: Record<string, unknown>) => {
      Object.assign(response, { isLoading: false }, answer)
      await nextTick()
    }
  }

  it('has the example once it arrived', async () => {
    const answer = exampleResponse()
    const { dashboard } = await import('./dashboard.backend')
    const result = dashboard.getExample({ schema, contentTypes: ['application/json'] })

    await answer({ data: example() })

    expect(result.data.map((e) => e.value)).toEqual(['{\n  "foo": 1\n}'])
  })

  it('is loading until the answer arrives and again during next()', async () => {
    const answer = exampleResponse()
    const { dashboard } = await import('./dashboard.backend')
    const result = dashboard.getExample({ schema, contentTypes: ['application/json'] })
    await nextTick()
    expect(result.isLoading).toBe(true)

    await answer({ data: example() })
    expect(result.isLoading).toBe(false)

    result.next()
    await answer({ isLoading: true })
    expect(result.isLoading).toBe(true)
  })

  it('has no error after a success that follows an error', async () => {
    const answer = exampleResponse()
    const { dashboard } = await import('./dashboard.backend')
    const result = dashboard.getExample({ schema, contentTypes: ['application/json'] })
    await answer({ data: null, error: 'Error: Internal Server Error: ' })
    expect(result.error).toBe('Error: Internal Server Error: ')

    result.next()
    await answer({ data: example(), error: null })

    expect(result.error).toBeNull()
    expect(result.data).toHaveLength(1)
  })
})
