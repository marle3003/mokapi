import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

import { defineComponent, h, nextTick, ref, type MaybeRefOrGetter, type Ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const events = ref<unknown>(null)
const isLoading = ref(true)
const getEvents = vi.fn()
const services = ref<unknown[]>([])
const getServices = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getEvents, getServices }), getMode: () => 'live' }),
}))

import { filterStorageKey } from './http-request-filter'
import { provideLogRole } from './log-role'
import { answer, recordEventRequests } from '@/test-support/event-requests'
import {
  httpRequestLogLabels, useHttpRequestLog,
  type HttpRequestLogOptions, type HttpRequestLogProps,
} from './use-http-request-log'

const namespaceLabel = { name: 'namespace', value: 'http' }
// stream messages are events of the same namespace, so a request log asks for requests only
const typeLabel = { name: 'type', value: 'request' }

describe('httpRequestLogLabels', () => {
  it('asks for the requests of all HTTP APIs', () => {
    expect(httpRequestLogLabels({})).toEqual([namespaceLabel, typeLabel])
  })

  it('narrows the log to its API, path and method', () => {
    expect(httpRequestLogLabels({ serviceName: 'Books API', path: '/books', method: 'GET' })).toEqual([
      namespaceLabel,
      typeLabel,
      { name: 'name', value: 'Books API' },
      { name: 'path', value: '/books' },
      { name: 'method', value: 'GET' },
    ])
  })

  it('ignores path and method without an API', () => {
    expect(httpRequestLogLabels({ path: '/books', method: 'GET' })).toEqual([namespaceLabel, typeLabel])
  })
})

describe('useHttpRequestLog', () => {
  let router: Router
  let wrapper: VueWrapper
  let log: ReturnType<typeof useHttpRequestLog>
  let table: HTMLElement

  async function mountLog(props: MaybeRefOrGetter<HttpRequestLogProps> = {}, options: HttpRequestLogOptions = { storageKey: 'test-filter', http: { webhook: false } }, url = '/log') {
    await router.push(url)
    table = document.createElement('table')
    wrapper = mount(defineComponent({
      setup() {
        log = useHttpRequestLog(props, ref(table), options)
        return () => null
      },
    }), { global: { plugins: [router] } })
  }

  function lastCall() {
    const calls = getEvents.mock.calls
    return calls[calls.length - 1][0]
  }

  beforeEach(() => {
    localStorage.clear()
    events.value = { items: [{ id: 'a' }, { id: 'b' }], total: 2 }
    isLoading.value = false
    services.value = []
    vi.clearAllMocks()
    getEvents.mockImplementation(() => ({ data: events, isLoading, close: vi.fn() }))
    getServices.mockImplementation(() => ({ services, isLoading, close: vi.fn() }))
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/log', component: { template: '<div/>' } }] })
  })
  afterEach(() => wrapper.unmount())

  it('asks for the events of its API with the fixed query of the log', async () => {
    await mountLog({ serviceName: 'Chat API' }, { storageKey: 'k', http: { stream: true, webhook: false } })

    expect(lastCall().labels).toEqual([namespaceLabel, typeLabel, { name: 'name', value: 'Chat API' }])
    expect(lastCall().http).toMatchObject({ stream: true, webhook: false })
    expect(log.events.value).toEqual([{ id: 'a' }, { id: 'b' }])
  })

  it('adds the filter of the user to the query and asks again when it changes', async () => {
    await mountLog({ serviceName: 'Chat API' })

    log.filter.url.checkbox = true
    log.filter.url.value = '/chat'
    await nextTick()

    expect(lastCall().http).toMatchObject({ url: '/chat', webhook: false })
  })

  it('saves the filter under the given key', async () => {
    await mountLog({ serviceName: 'Chat API' }, { storageKey: 'http-streams-filter-Chat API', http: { stream: true } })

    log.filter.url.value = '/chat'
    await nextTick()

    expect(JSON.parse(localStorage.getItem('http-streams-filter-Chat API')!).url.value).toBe('/chat')
    expect(localStorage.getItem('http-requests-filter-Chat API')).toBeNull()
  })

  it('restores the saved filter of its key', async () => {
    localStorage.setItem('test-filter', JSON.stringify({ url: { checkbox: true, value: '/saved' } }))

    await mountLog({ serviceName: 'Chat API' })

    expect(log.filter.url.value).toBe('/saved')
    expect(lastCall().http).toMatchObject({ url: '/saved' })
  })

  it('loads no API list in the log of one API', async () => {
    await mountLog({ serviceName: 'Chat API' })

    expect(log.serviceNames.value).toEqual([])
    expect(getServices).not.toHaveBeenCalled()
  })

  it('starts the log of all APIs without a filter and suggests the first API in the editor', async () => {
    services.value = [{ name: 'One' }, { name: 'Two' }]

    await mountLog()
    await nextTick()

    expect(getServices).toHaveBeenCalledWith('http', false)
    expect(log.serviceNames.value).toEqual(['One', 'Two'])
    expect(log.filter.service.value).toEqual(['One'])
    expect(log.filter.service.state).toBe('Not')
    expect(lastCall().labels).toEqual([namespaceLabel, typeLabel])
  })

  it('clears every filter, also Only failed, and suggests the first API again', async () => {
    services.value = [{ name: 'One' }, { name: 'Two' }]
    await mountLog()
    log.filter.url.checkbox = true
    log.filter.url.value = '/pet'
    log.filter.failed = true
    await nextTick()

    log.clearFilter()
    await nextTick()

    expect(log.filter.failed).toBe(false)
    expect(log.filter.url.value).toBe('')
    expect(log.filter.service.value).toEqual(['One'])
    expect(lastCall().http).toEqual({ webhook: false })
    expect(lastCall().failed).toBeUndefined()
  })

  it('leaves the choice of the panel tab to the user', async () => {
    await mountLog()
    expect(log.pickedTab.value).toBeUndefined()

    log.pickedTab.value = 'Headers'

    expect(log.pickedTab.value).toBe('Headers')
  })

  describe('with answers of the API', () => {
    interface Request {
      query: { page: number, size: number, failed?: boolean, labels: unknown[], http: object }
      data: Ref<unknown>
      isLoading: Ref<boolean>
      hasData: Ref<boolean>
      error: Ref<string | null>
      refresh: ReturnType<typeof vi.fn>
      close: ReturnType<typeof vi.fn>
    }

    let requests: Request[]

    // the requests for the rows of the log and those for the number of failed requests
    const rowRequests = () => requests.filter(r => r.query.size !== 1)
    const countRequests = () => requests.filter(r => r.query.size === 1)
    const rows = () => rowRequests()[rowRequests().length - 1]!
    const count = () => countRequests()[countRequests().length - 1]!

    async function answer(request: Request, ids: string[], total = ids.length) {
      request.data.value = { items: ids.map(id => ({ id })), total }
      request.hasData.value = true
      request.isLoading.value = false
      await nextTick()
    }

    const mountCounting = (props: MaybeRefOrGetter<HttpRequestLogProps> = { serviceName: 'Chat API' }) =>
      mountLog(props, { storageKey: 'test-filter', http: { webhook: false }, countFailed: true })

    beforeEach(() => {
      requests = []
      getEvents.mockImplementation(query => {
        const request: Request = {
          query, data: ref({ items: [], total: 0 }), isLoading: ref(true), hasData: ref(false),
          error: ref(null), refresh: vi.fn(), close: vi.fn(),
        }
        requests.push(request)
        return request
      })
    })

    it('tells an empty log, nothing failed and no match apart', async () => {
      await mountCounting()
      await answer(rows(), [])
      expect(log.state.value).toBe('empty')

      log.filter.failed = true
      await nextTick()
      await answer(rows(), [])
      expect(log.state.value).toBe('nothing-failed')

      log.filter.url.checkbox = true
      log.filter.url.value = '/pet'
      await nextTick()
      await answer(rows(), [])
      expect(log.state.value).toBe('no-match')
    })

    it('counts the failed requests of the place and the other filters', async () => {
      await mountCounting()
      log.filter.url.checkbox = true
      log.filter.url.value = '/pet'
      await nextTick()

      expect(count().query).toEqual({
        labels: [namespaceLabel, typeLabel, { name: 'name', value: 'Chat API' }],
        http: { url: '/pet', webhook: false },
        failed: true, page: 1, size: 1,
      })
      expect(log.failedCount.value).toBeUndefined()

      await answer(count(), ['x'], 5)
      expect(log.failedCount.value).toBe(5)
    })

    it('does not count for a log without Only failed', async () => {
      await mountLog({ serviceName: 'Chat API' })

      expect(countRequests()).toHaveLength(0)
    })

    it('stays paused when the filter is edited without changing what is asked for', async () => {
      await mountCounting()
      log.togglePause()
      await nextTick()
      const sent = requests.length

      // the URL filter is switched off
      log.filter.url.value = '/pet'
      await nextTick()

      expect(log.paused.value).toBe(true)
      expect(requests).toHaveLength(sent)
    })
  })

  describe('when the place changes from a path to its API', () => {
    const path = { serviceName: 'Chat API', path: '/chat', method: 'GET' }
    const pathKey = 'http-requests-filter-Chat API-/chat-GET'
    const serviceKey = 'http-requests-filter-Chat API'
    let place: Ref<HttpRequestLogProps>
    let api: ReturnType<typeof recordEventRequests>

    async function mountAtPath() {
      api = recordEventRequests(getEvents)
      place = ref<HttpRequestLogProps>(path)
      await mountLog(place, {
        storageKey: () => filterStorageKey(place.value.serviceName, place.value.path, place.value.method),
        http: { webhook: false },
        countFailed: true,
      })
    }

    it('keeps the filters and saves them under the key of the API', async () => {
      localStorage.setItem(serviceKey, JSON.stringify({ url: { checkbox: true, value: '/saved' } }))
      await mountAtPath()
      log.filter.failed = true
      log.filter.url.checkbox = true
      log.filter.url.value = '/chat'
      await nextTick()

      place.value = { serviceName: 'Chat API' }
      await nextTick()

      expect(log.filter.failed).toBe(true)
      expect(log.filter.url.value).toBe('/chat')
      expect(JSON.parse(localStorage.getItem(serviceKey)!)).toMatchObject({ failed: true, url: { value: '/chat' } })
      expect(JSON.parse(localStorage.getItem(pathKey)!)).toMatchObject({ failed: true, url: { value: '/chat' } })
    })

    it('asks once for the whole API and keeps the old rows until the answer arrives', async () => {
      await mountAtPath()
      await answer(api.rows(), ['a', 'b'])
      const sent = api.rowRequests().length

      place.value = { serviceName: 'Chat API' }
      await nextTick()

      expect(api.rowRequests()).toHaveLength(sent + 1)
      expect(api.rows().query.labels).toEqual([namespaceLabel, typeLabel, { name: 'name', value: 'Chat API' }])
      expect(log.events.value.map((e: { id: string }) => e.id)).toEqual(['a', 'b'])
      expect(log.state.value).toBe('list')

      await answer(api.rows(), ['c'])
      expect(log.events.value.map((e: { id: string }) => e.id)).toEqual(['c'])
    })

    it('starts on page 1 with the same single request', async () => {
      await mountAtPath()
      log.paging.current = 3
      await nextTick()
      const sent = api.rowRequests().length

      place.value = { serviceName: 'Chat API' }
      await nextTick()

      expect(api.rowRequests()).toHaveLength(sent + 1)
      expect(api.rows().query.page).toBe(1)
    })

    it('follows the fixed query of the log too', async () => {
      api = recordEventRequests(getEvents)
      const http = ref({ webhook: false })
      await mountLog({ serviceName: 'Chat API' }, { storageKey: 'k', http })

      http.value = { webhook: true }
      await nextTick()

      expect(api.rows().query).toMatchObject({ http: { webhook: true } })
    })
  })

  describe('selection', () => {
    it('reads the selected request from the address', async () => {
      await mountLog({}, undefined, '/log?request=b')

      expect(log.selectedId.value).toBe('b')
    })

    it('lets Escape close the open filter popover before the selection', async () => {
      await mountLog({}, undefined, '/log?request=b')
      log.editingFilter.value = 'url'

      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
      await nextTick()

      expect(log.editingFilter.value).toBeUndefined()
      expect(log.selectedId.value).toBe('b')
    })
  })

  describe('as the log of an entry behind its request', () => {
    async function mountOpener() {
      await router.push('/log')
      wrapper = mount(defineComponent({
        setup() {
          provideLogRole('opener')
          return () => h(defineComponent({
            setup() {
              log = useHttpRequestLog({}, ref(table), { storageKey: 'test-filter', http: {} })
              return () => null
            },
          }))
        },
      }), { global: { plugins: [router] } })
    }

    it('takes over the saved filter again when the request goes away', async () => {
      await mountOpener()
      await router.push('/log?request=a')
      localStorage.setItem('test-filter', JSON.stringify({ failed: true }))

      await router.back()

      await vi.waitFor(() => expect(log.filter.failed).toBe(true))
      expect(lastCall().failed).toBe(true)
    })

    it('takes over a filter that was turned off', async () => {
      localStorage.setItem('test-filter', JSON.stringify({ failed: true }))
      await mountOpener()
      await router.push('/log?request=a')
      localStorage.setItem('test-filter', JSON.stringify({ failed: false }))

      await router.back()

      await vi.waitFor(() => expect(log.filter.failed).toBe(false))
    })

    it('keeps its own filter while the request is open', async () => {
      await mountOpener()
      await router.push('/log?request=a')
      localStorage.setItem('test-filter', JSON.stringify({ failed: true }))
      await nextTick()

      expect(log.filter.failed).toBe(false)
    })

    it('does not touch the filter objects when the saved filter did not change', async () => {
      await mountOpener()
      const url = log.filter.url
      await router.push('/log?request=a')

      await router.back()
      await nextTick()

      expect(log.filter.url).toBe(url)
    })
  })
})
