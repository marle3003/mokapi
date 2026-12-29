import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import dayjs from 'dayjs'
import { defineComponent, nextTick, reactive, ref, toRef, type Ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const eventPage = ref<ServiceEventPage>({ items: [], page: 1, size: 1000, total: 0 })
const eventsLoading = ref(false)
const hasData = ref(true)
const services = ref<Service[]>([])
const servicesLoading = ref(false)
const appMetrics = reactive<{ data: unknown, isLoading: boolean }>({ data: [], isLoading: false })
const websocketMetrics = reactive<{ data: unknown, isLoading: boolean }>({ data: [], isLoading: false })
const jobs = ref<JobInfo[] | null>([])
const getEvents = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: ref({
      getEvents,
      getServices: () => ({ services, isLoading: servicesLoading, close: () => {} }),
      getMetrics: (type: string) => Object.assign(type === 'app' ? appMetrics : websocketMetrics, { close: () => {} }),
      getJobs: () => ({ data: jobs, isLoading: ref(false), error: ref(null), status: ref(undefined), retry: () => {}, close: () => {} }),
    }),
    getMode: () => 'live',
  }),
  getRouteName: (name: string) => ref(name),
}))

import { useOverview } from './use-overview'

const t = (minute: number) => `2026-02-14T10:${String(minute).padStart(2, '0')}:00.000Z`

// a failed request of `path`, every path is a problem of its own
function failed(id: string, path: string, minute: number): ServiceEvent {
  return {
    id, time: t(minute),
    traits: { namespace: 'http', type: 'request', name: 'Shop', method: 'GET', path },
    failure: { status: '404 Not Found', reason: 'no matching endpoint found' },
    data: { request: { method: 'GET', url: path } } as unknown as ServiceEvent['data'],
  }
}

// seven problems, /p7 is the newest
const seven = () => Array.from({ length: 7 }, (_, i) => failed(`e${i + 1}`, `/p${i + 1}`, i + 1))

describe('useOverview', () => {
  let router: Router
  let wrapper: VueWrapper
  let overview: ReturnType<typeof useOverview>
  const activeServices = ref(['http'])

  const items = (events: ServiceEvent[]) => { eventPage.value = { items: events, page: 1, size: 1000, total: events.length } }
  const rows = () => overview.rows.value.map(row => row.problem.title)
  const query = () => router.currentRoute.value.query

  async function mountOverview(url = '/') {
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        overview = useOverview(() => activeServices.value, ref(null) as Ref<HTMLElement | null>)
        return () => null
      },
    }), { global: { plugins: [router] } })
    await flushPromises()
  }

  beforeEach(() => {
    vi.clearAllMocks()
    activeServices.value = ['http']
    hasData.value = true
    eventsLoading.value = false
    servicesLoading.value = false
    appMetrics.isLoading = false
    websocketMetrics.isLoading = false
    services.value = [{ name: 'Shop', type: 'http', metrics: { requests_total: 3 } } as unknown as Service]
    appMetrics.data = [{ name: 'app_start_timestamp', value: '1771063200' }, { name: 'app_memory_usage_bytes', value: '58100000' }]
    websocketMetrics.data = []
    jobs.value = []
    items([])
    getEvents.mockImplementation(() => ({ data: eventPage, isLoading: eventsLoading, hasData, close: vi.fn() }))
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }] })
  })
  afterEach(() => wrapper.unmount())

  it('asks for the failed events, as many as the API returns at once', async () => {
    await mountOverview()

    expect(getEvents.mock.calls[0][0]).toMatchObject({ failed: true, page: 1, size: 1000 })
  })

  it('claims no result before the events, services and metrics are there', async () => {
    hasData.value = false
    await mountOverview()
    expect(overview.state.value).toBe('loading')

    hasData.value = true
    services.value = []
    await nextTick()
    expect(overview.state.value).toBe('loading')

    services.value = [{ name: 'Shop', type: 'http', metrics: { requests_total: 1 } } as unknown as Service]
    appMetrics.data = null
    await nextTick()
    expect(overview.state.value).toBe('loading')
  })

  it('reports that the events could not be loaded', async () => {
    hasData.value = false
    await mountOverview()

    expect(overview.loadFailure.value).toBe('problems')
    expect(overview.state.value).toBe('loading')
  })

  it.each([
    ['services', () => { services.value = [] }, servicesLoading],
    ['metrics', () => { appMetrics.data = null }, toRef(appMetrics, 'isLoading')],
  ])('says that the %s could not be loaded, until a reload succeeds', async (name, fail, loading) => {
    const loadedServices = services.value
    const loadedMetrics = appMetrics.data
    fail()
    loading.value = true
    await mountOverview()
    expect(overview.loadFailure.value).toBeUndefined()

    loading.value = false
    await nextTick()
    expect(overview.loadFailure.value).toBe(name)
    expect(overview.state.value).toBe('loading')

    // a running reload doesn't end the failure
    loading.value = true
    await nextTick()
    expect(overview.loadFailure.value).toBe(name)

    services.value = loadedServices
    appMetrics.data = loadedMetrics
    await nextTick()
    expect(overview.loadFailure.value).toBeUndefined()
    expect(overview.state.value).toBe('none')
  })

  it('holds the problems back while the metrics are loading, but not when they failed', async () => {
    items(seven())
    appMetrics.data = null
    appMetrics.isLoading = true
    await mountOverview()
    expect(overview.state.value).toBe('loading')

    appMetrics.isLoading = false
    await nextTick()
    expect(overview.state.value).toBe('problems')
    expect(overview.loaded.value).toBe(false)

    // the table must not come and go with every automatic reload
    appMetrics.isLoading = true
    await nextTick()
    expect(overview.state.value).toBe('problems')
  })

  it('keeps the problems when two requests failed and a reload brings only one of them', async () => {
    items(seven())
    const loadedServices = services.value
    services.value = []
    appMetrics.data = null
    await mountOverview()
    expect(overview.loadFailure.value).toBe('services')
    expect(overview.state.value).toBe('problems')

    servicesLoading.value = true
    appMetrics.isLoading = true
    await nextTick()
    services.value = loadedServices
    servicesLoading.value = false
    await nextTick()

    expect(overview.loadFailure.value).toBe('metrics')
    expect(overview.state.value).toBe('problems')
  })

  it('shows the problems when one request failed and another one is still running', async () => {
    items(seven())
    services.value = []
    appMetrics.data = null
    appMetrics.isLoading = true
    await mountOverview()

    expect(overview.loadFailure.value).toBe('services')
    expect(overview.state.value).toBe('problems')
  })

  it('reports no failure when a WebSocket API is added and its metrics are requested for the first time', async () => {
    await mountOverview()
    websocketMetrics.data = null
    websocketMetrics.isLoading = true

    activeServices.value = ['http', 'websocket']
    expect(overview.loadFailure.value).toBeUndefined()
    await nextTick()
    expect(overview.loadFailure.value).toBeUndefined()
  })

  it('keeps metrics and job runs over a reload that failed', async () => {
    appMetrics.data = [...appMetrics.data as object[], { name: 'app_job_run_total', value: '4' }]
    jobs.value = [{ lastRun: { time: t(9) } }] as unknown as JobInfo[]
    await mountOverview()
    const tiles = overview.tiles.value
    const memory = overview.runtime.value?.memory

    appMetrics.data = null
    jobs.value = null
    await nextTick()

    expect(overview.loadFailure.value).toBeUndefined()
    expect(overview.state.value).toBe('none')
    expect(overview.tiles.value).toEqual(tiles)
    expect(overview.runtime.value?.memory).toBe(memory)
  })

  it('shows 5 rows until all are asked for', async () => {
    items(seven())
    await mountOverview()

    expect(rows()).toEqual(['/p7', '/p6', '/p5', '/p4', '/p3'])

    overview.toggleExpanded()
    expect(rows()).toHaveLength(7)

    overview.toggleExpanded()
    expect(rows()).toHaveLength(5)
  })

  it('keeps the selected row visible when it falls behind the latest 5', async () => {
    items(seven())
    await mountOverview('/?event=e1')

    expect(rows()).toEqual(['/p7', '/p6', '/p5', '/p4', '/p3', '/p1'])
    expect(overview.selectedEvent.value?.id).toBe('e1')
  })

  it('keeps selection and expanded list over a live update', async () => {
    items(seven())
    await mountOverview('/?event=e4')
    overview.toggleExpanded()

    items([failed('new', '/new', 30), ...seven()])
    await flushPromises()

    expect(rows()).toHaveLength(8)
    expect(query()).toEqual({ event: 'e4' })
    expect(overview.selectedProblem.value?.title).toBe('/p4')
  })

  it('moves to the newest event of the problem when the selected one is no longer kept', async () => {
    items([failed('a', '/p', 1), failed('b', '/p', 2)])
    await mountOverview('/?event=a')

    items([failed('b', '/p', 2), failed('c', '/p', 3)])
    await flushPromises()

    expect(query()).toEqual({ event: 'c' })
    expect(overview.selectedEvent.value?.id).toBe('c')
  })

  it('has no event for a selected problem that is gone', async () => {
    items([failed('a', '/p', 1), failed('b', '/q', 2)])
    await mountOverview('/?event=a')

    items([failed('b', '/q', 2)])
    await flushPromises()

    expect(query()).toEqual({ event: 'a' })
    expect(overview.selectedEvent.value).toBeUndefined()
  })

  it('does not jump for a link to an event that is not kept', async () => {
    items([failed('a', '/p', 1)])
    await mountOverview('/?event=gone')

    expect(query()).toEqual({ event: 'gone' })
    expect(overview.selectedProblem.value).toBeUndefined()
  })

  it('has one id per row for the arrow keys, the selected one for its row', async () => {
    items([failed('a', '/p', 1), failed('b', '/p', 2), failed('c', '/q', 3)])
    await mountOverview('/?event=a')

    expect(overview.rows.value.map(row => row.eventId)).toEqual(['c', 'a'])
  })

  it('tells about older errors only without problems', async () => {
    services.value = [{ name: 'Shop', type: 'http', metrics: { requests_total: 3, requests_errors_total: 2 } } as unknown as Service]
    await mountOverview()

    expect(overview.state.value).toBe('none')
    expect(overview.olderErrors.value).toBe(true)

    items([failed('a', '/p', 1)])
    await nextTick()
    expect(overview.olderErrors.value).toBe(false)
  })

  it('counts the services that are ready', async () => {
    services.value = [{ name: 'a', type: 'http', metrics: {} }, { name: 'b', type: 'http', metrics: {} }] as unknown as Service[]
    await mountOverview()

    expect(overview.state.value).toBe('waiting')
    expect(overview.serviceCount.value).toBe(2)
  })

  it('has the uptime, the start and the memory of Mokapi, the uptime runs while the page is open', async () => {
    const start = 1771063200
    vi.useFakeTimers({ now: (start + 38 * 60) * 1000 })
    await mountOverview()

    expect(overview.runtime.value).toEqual({
      uptime: '38 minutes',
      since: dayjs.unix(start).format('HH:mm:ss'),
      sinceTitle: dayjs.unix(start).format('YYYY-MM-DD HH:mm:ss'),
      memory: '55 MB',
    })

    await vi.advanceTimersByTimeAsync(60_000)
    expect(overview.runtime.value?.uptime).toBe('39 minutes')
    vi.useRealTimers()
  })

  it('takes count and last run of the jobs tile from the metrics and the jobs', async () => {
    appMetrics.data = [{ name: 'app_job_run_total', value: '4' }]
    jobs.value = [{ lastRun: { time: t(5) } }, { lastRun: { time: t(9) } }, {}] as unknown as JobInfo[]
    await mountOverview()

    expect(overview.tiles.value[overview.tiles.value.length - 1]).toEqual({ type: 'jobs', label: 'Job runs', count: 4, failed: 0, lastActivity: Date.parse(t(9)) / 1000 })
  })
})
