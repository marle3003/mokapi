import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive, ref, shallowRef } from 'vue'
import type { ServiceResult } from '@/types/dashboard'

const route = reactive({ name: 'httpService', params: { service: 'Petstore' } as Record<string, string> })
vi.mock('vue-router', () => ({ useRoute: () => route }))

const getService = vi.fn()
const dashboard = shallowRef({ getService })
vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard }),
  getRouteName: (name: string) => ({ value: name }),
}))

import { useService, useServiceByName } from './service'

function fakeResult() {
  const result = {
    service: ref<Service | null>(null),
    isLoading: ref(true),
    error: ref<string | null>(null),
    notFound: ref(false),
    refresh: vi.fn(),
    close: vi.fn(),
  }
  return result satisfies ServiceResult
}

const petstore = { name: 'Petstore', type: 'http' } as Service

describe('useServiceByName', () => {
  let result: ReturnType<typeof fakeResult>

  beforeEach(() => {
    route.params = { service: 'Petstore' }
    result = fakeResult()
    getService.mockReset()
    getService.mockReturnValue(result)
  })

  it('asks the dashboard for the service of the name and not for the one of the route', () => {
    useServiceByName<KafkaService>('kafka', () => 'Kafka World')

    expect(getService).toHaveBeenCalledOnce()
    expect(getService).toHaveBeenCalledWith('Kafka World', 'kafka')
  })

  it('has the service and its load state', async () => {
    const { service, loadState, retry } = useServiceByName<HttpService>('http', () => 'Petstore')
    expect(loadState.value).toEqual({ status: 'loading' })

    result.service.value = petstore
    await nextTick()
    retry()

    expect(service.value).toEqual(petstore)
    expect(loadState.value).toEqual({ status: 'ready' })
    expect(result.refresh).toHaveBeenCalledOnce()
  })

  it('starts over with another name and closes the first request', async () => {
    const name = ref<string | undefined>('Petstore')
    const { loadState } = useServiceByName<HttpService>('http', name)
    result.service.value = petstore
    await nextTick()
    getService.mockReturnValue(fakeResult())

    name.value = 'Books'
    await nextTick()

    expect(result.close).toHaveBeenCalledOnce()
    expect(getService).toHaveBeenLastCalledWith('Books', 'http')
    expect(loadState.value).toEqual({ status: 'loading' })
  })

  it('starts over with another type, a view for results of any protocol has one name for two services', async () => {
    const type = ref<ServiceType>('kafka')
    useServiceByName<KafkaService>(type, () => 'Orders')
    getService.mockReturnValue(fakeResult())

    type.value = 'mqtt'
    await nextTick()

    expect(result.close).toHaveBeenCalledOnce()
    expect(getService).toHaveBeenLastCalledWith('Orders', 'mqtt')
  })

  it('asks for nothing without a name', () => {
    const { service } = useServiceByName<HttpService>('http', () => undefined)

    expect(getService).not.toHaveBeenCalled()
    expect(service.value).toBeUndefined()
  })
})

describe('useService', () => {
  let result: ReturnType<typeof fakeResult>

  beforeEach(() => {
    route.name = 'httpService'
    route.params = { service: 'Petstore' }
    result = fakeResult()
    getService.mockReset()
    getService.mockReturnValue(result)
  })

  it('asks the dashboard for the service of the route', () => {
    useService<HttpService>('http')

    expect(getService).toHaveBeenCalledWith('Petstore', 'http')
  })

  it('is loading until the service or a failure arrives', () => {
    const { loadState } = useService<HttpService>('http')

    expect(loadState.value).toEqual({ status: 'loading' })
  })

  it('is ready with the service', async () => {
    const { service, loadState } = useService<HttpService>('http')

    result.service.value = petstore
    await nextTick()

    expect(service.value).toEqual(petstore)
    expect(loadState.value).toEqual({ status: 'ready' })
  })

  it('is not found for an unknown service', async () => {
    const { service, loadState } = useService<HttpService>('http')

    result.notFound.value = true
    await nextTick()

    expect(service.value).toBeUndefined()
    expect(loadState.value).toEqual({ status: 'notFound' })
  })

  it('is failed with the reason when the first request failed', async () => {
    const { service, loadState } = useService<HttpService>('http')

    result.error.value = 'Error: Internal Server Error: boom'
    await nextTick()

    expect(service.value).toBeUndefined()
    expect(loadState.value).toEqual({ status: 'failed', reason: 'Error: Internal Server Error: boom' })
  })

  it('is failed and still has the service when a reload failed', async () => {
    const { service, loadState } = useService<HttpService>('http')
    result.service.value = petstore
    await nextTick()

    result.error.value = 'TypeError: Failed to fetch'
    await nextTick()

    expect(service.value).toEqual(petstore)
    expect(loadState.value).toEqual({ status: 'failed', reason: 'TypeError: Failed to fetch' })

    result.error.value = null
    await nextTick()
    expect(loadState.value).toEqual({ status: 'ready' })
  })

  it('retries the request', () => {
    const { retry } = useService<HttpService>('http')

    retry()

    expect(result.refresh).toHaveBeenCalledOnce()
  })

  it('starts over when the route shows another service and closes the first request', async () => {
    const { loadState } = useService<HttpService>('http')
    result.service.value = petstore
    await nextTick()
    const next = fakeResult()
    getService.mockReturnValue(next)

    route.params = { service: 'Books' }
    await nextTick()

    expect(result.close).toHaveBeenCalledOnce()
    expect(getService).toHaveBeenLastCalledWith('Books', 'http')
    expect(loadState.value).toEqual({ status: 'loading' })
  })

  describe('onServicePage', () => {
    it.each(['httpService', 'httpServiceLog', 'httpServiceStreams'])('is true on %s', (name) => {
      route.name = name

      expect(useService<HttpService>('http').onServicePage.value).toBe(true)
    })

    it.each(['httpPath', 'httpOperation', 'httpRequest', 'kafkaService'])('is false on %s', (name) => {
      route.name = name

      expect(useService<HttpService>('http').onServicePage.value).toBe(false)
    })

    it('follows the type of the service', () => {
      route.name = 'kafkaServiceLog'

      expect(useService<KafkaService>('kafka').onServicePage.value).toBe(true)
    })
  })
})
