import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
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

import {
  httpRequestLogLabels, httpRequestLogState, loadFailureText, useHttpRequestLog,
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

describe('httpRequestLogState', () => {
  const answer = { total: 0, failedOnly: false, filtered: false }

  it.each([
    ['loading', 'before the first answer', false, undefined],
    ['failed', 'without an answer because the request failed', true, undefined],
    ['list', 'with requests', false, { ...answer, total: 3 }],
    ['list', 'with requests of a filtered log', false, { total: 3, failedOnly: true, filtered: true }],
    ['empty', 'without any request', false, answer],
    ['nothing-failed', 'when Only failed finds nothing', false, { ...answer, failedOnly: true }],
    ['no-match', 'when a filter finds nothing', false, { ...answer, filtered: true }],
    ['no-match', 'when Only failed and another filter find nothing', false, { total: 0, failedOnly: true, filtered: true }],
  ] as const)('is %s %s', (expected, _, loadFailed, shown) => {
    expect(httpRequestLogState(loadFailed, shown)).toBe(expected)
  })
})

describe('loadFailureText', () => {
  // what a browser says if fetch doesn't get a response: Chrome, Firefox and Safari differ
  it.each([
    'TypeError: Failed to fetch',
    'TypeError: NetworkError when attempting to fetch resource.',
    'TypeError: Load failed',
  ])('says in a sentence that Mokapi does not answer for "%s"', error => {
    expect(loadFailureText(error)).toBe("Mokapi doesn't answer. Check that it's running, then try again.")
  })

  it('keeps the message of the API', () => {
    expect(loadFailureText('Error: Internal Server Error: event store is unavailable'))
      .toBe('Internal Server Error: event store is unavailable')
  })
})

describe('useHttpRequestLog', () => {
  let router: Router
  let wrapper: VueWrapper
  let log: ReturnType<typeof useHttpRequestLog>
  let table: HTMLElement

  async function mountLog(props: HttpRequestLogProps = {}, options: HttpRequestLogOptions = { storageKey: 'test-filter', http: { webhook: false } }, url = '/log') {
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

    // like the dashboard: a failed reload keeps the events that are there
    async function fail(request: Request, message = 'Error: Bad Request: invalid filter') {
      request.error.value = message
      request.isLoading.value = false
      await nextTick()
    }

    const shownIds = () => log.events.value.map(e => e.id)

    const mountCounting = (props: HttpRequestLogProps = { serviceName: 'Chat API' }) =>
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

    it('is loading until the first answer', async () => {
      await mountCounting()

      expect(log.state.value).toBe('loading')
      expect(log.result.value).toBeNull()

      await answer(rows(), ['a'])

      expect(log.state.value).toBe('list')
      expect(shownIds()).toEqual(['a'])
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

    it('keeps the rows and their state until a new filter is answered', async () => {
      await mountCounting()
      await answer(rows(), ['a', 'b'])

      log.filter.failed = true
      await nextTick()
      expect(shownIds()).toEqual(['a', 'b'])
      expect(log.state.value).toBe('list')

      await answer(rows(), [])
      expect(log.state.value).toBe('nothing-failed')

      log.clearFilter()
      await nextTick()
      expect(log.state.value).toBe('nothing-failed')
    })

    it('keeps the rows until the next page is answered', async () => {
      await mountCounting()
      await answer(rows(), ['a'], 30)

      log.paging.current = 2
      await nextTick()
      expect(shownIds()).toEqual(['a'])

      await answer(rows(), ['z'], 30)
      expect(shownIds()).toEqual(['z'])
    })

    it('shows the failure of a first load, also while it is repeated', async () => {
      await mountCounting()

      await fail(rows())
      expect(log.state.value).toBe('failed')
      expect(log.loadFailure.value).toBe('Bad Request: invalid filter')

      log.retry()
      expect(rows().refresh).toHaveBeenCalledOnce()
      expect(count().refresh).toHaveBeenCalledOnce()
      rows().isLoading.value = true
      await nextTick()
      expect(log.state.value).toBe('failed')

      rows().error.value = null
      await answer(rows(), ['a'])
      expect(log.state.value).toBe('list')
      expect(log.loadFailure.value).toBeNull()
    })

    it('keeps the rows when a reload fails', async () => {
      await mountCounting()
      await answer(rows(), ['a'])

      await fail(rows())

      expect(shownIds()).toEqual(['a'])
      expect(log.state.value).toBe('list')
      expect(log.loadFailure.value).toBeNull()
    })

    it('shows the failure of a new query instead of the rows of the old one', async () => {
      await mountCounting()
      await answer(rows(), ['a'])
      log.filter.url.checkbox = true
      log.filter.url.value = '['
      await nextTick()

      await fail(rows())

      expect(log.state.value).toBe('failed')
      expect(shownIds()).toEqual([])
      expect(log.result.value).toBeNull()

      log.clearFilter()
      await nextTick()
      expect(log.state.value).toBe('loading')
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

    it('keeps the count until the one of a new filter is there, and drops it if that fails', async () => {
      await mountCounting()
      await answer(count(), ['x'], 5)

      log.filter.url.checkbox = true
      log.filter.url.value = '/pet'
      await nextTick()
      expect(log.failedCount.value).toBe(5)

      await fail(count())
      expect(log.failedCount.value).toBeUndefined()
    })

    it('takes the total of the log as count while Only failed is on, without a second request', async () => {
      await mountCounting()
      await answer(count(), ['x'], 5)
      const counted = countRequests().length

      log.filter.failed = true
      await nextTick()

      expect(count().close).toHaveBeenCalledOnce()
      expect(countRequests()).toHaveLength(counted)
      expect(rows().query.failed).toBe(true)
      expect(rows().query.http).toEqual({ webhook: false })
      expect(log.failedCount.value).toBe(5)

      await answer(rows(), ['a'], 7)
      expect(log.failedCount.value).toBe(7)

      log.filter.failed = false
      await nextTick()
      expect(countRequests()).toHaveLength(counted + 1)
      expect(rows().query.failed).toBeUndefined()
      expect(log.failedCount.value).toBe(7)
    })

    it('drops the count if the log fails to load while Only failed is on', async () => {
      await mountCounting()
      log.filter.failed = true
      await nextTick()
      await answer(rows(), ['a'], 7)

      log.filter.url.checkbox = true
      log.filter.url.value = '['
      await nextTick()
      await fail(rows())

      expect(log.failedCount.value).toBeUndefined()
    })

    it('starts on page 1 after Only failed is switched on or off', async () => {
      await mountCounting()

      log.paging.current = 3
      await nextTick()
      log.filter.failed = true
      await nextTick()
      expect(rows().query.page).toBe(1)

      log.paging.current = 2
      await nextTick()
      log.filter.failed = false
      await nextTick()
      expect(rows().query.page).toBe(1)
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

    it('pauses the count together with the log', async () => {
      await mountCounting()
      await answer(rows(), ['a'])
      await answer(count(), ['x'], 5)
      const sent = requests.length

      log.togglePause()
      await nextTick()

      expect(rows().close).toHaveBeenCalledOnce()
      expect(count().close).toHaveBeenCalledOnce()
      expect(requests).toHaveLength(sent)

      log.togglePause()
      await nextTick()

      expect(requests).toHaveLength(sent + 2)
      expect(log.failedCount.value).toBe(5)
      expect(shownIds()).toEqual(['a'])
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
})
