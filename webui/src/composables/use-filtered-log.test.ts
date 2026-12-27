import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, reactive, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const getEvents = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => 'live' }),
}))

import { loadFailureText, logState, useFilteredLog } from './use-filtered-log'
import { answer, fail, recordEventRequests } from '@/test-support/event-requests'
import { useLogPause } from './log-pause'

describe('logState', () => {
  const answer = { total: 0, failedOnly: false, filtered: false }

  it.each([
    ['loading', 'before the first answer', false, undefined],
    ['failed', 'without an answer because the request failed', true, undefined],
    ['list', 'with entries', false, { ...answer, total: 3 }],
    ['list', 'with entries of a filtered log', false, { total: 3, failedOnly: true, filtered: true }],
    ['empty', 'without any entry', false, answer],
    ['nothing-failed', 'when Only failed finds nothing', false, { ...answer, failedOnly: true }],
    ['no-match', 'when a filter finds nothing', false, { ...answer, filtered: true }],
    ['no-match', 'when Only failed and another filter find nothing', false, { total: 0, failedOnly: true, filtered: true }],
  ] as const)('is %s %s', (expected, _, loadFailed, shown) => {
    expect(logState(loadFailed, shown)).toBe(expected)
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

describe('useFilteredLog', () => {
  let router: Router
  let wrapper: VueWrapper
  let log: ReturnType<typeof useFilteredLog>
  // what a log asks for: a filter of its own and Only failed
  let filter: { name: string, failed: boolean }

  let api: ReturnType<typeof recordEventRequests>
  const rows = () => api.rows()
  const count = () => api.count()

  async function mountLog(options: { countFailed?: boolean, pause?: ReturnType<typeof useLogPause> } = { countFailed: true }) {
    await router.push('/log')
    wrapper = mount(defineComponent({
      setup() {
        log = useFilteredLog(() => ({
          labels: [{ name: 'name', value: filter.name }],
          ...(filter.failed && { failed: true }),
        }), { filtered: () => filter.name !== '', ...options })
        return () => null
      },
    }), { global: { plugins: [router] } })
  }

  const shownIds = () => log.events.value.map(e => e.id)

  beforeEach(() => {
    localStorage.clear()
    filter = reactive({ name: '', failed: false })
    getEvents.mockReset()
    api = recordEventRequests(getEvents)
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/log', component: { template: '<div/>' } }] })
  })
  afterEach(() => wrapper.unmount())

  it('is loading until the first answer', async () => {
    await mountLog()

    expect(log.state.value).toBe('loading')
    expect(log.result.value).toBeNull()

    await answer(rows(), ['a'])

    expect(log.state.value).toBe('list')
    expect(shownIds()).toEqual(['a'])
  })

  it('keeps the rows and their state until a new filter is answered', async () => {
    await mountLog()
    await answer(rows(), ['a', 'b'])

    filter.failed = true
    await nextTick()
    expect(shownIds()).toEqual(['a', 'b'])
    expect(log.state.value).toBe('list')

    await answer(rows(), [])
    expect(log.state.value).toBe('nothing-failed')

    filter.failed = false
    await nextTick()
    expect(log.state.value).toBe('nothing-failed')
  })

  it('tells by the filter of the log whether nothing matches', async () => {
    await mountLog()
    await answer(rows(), [])
    expect(log.state.value).toBe('empty')

    filter.name = 'x'
    await nextTick()
    await answer(rows(), [])
    expect(log.state.value).toBe('no-match')
  })

  it('keeps the rows until the next page is answered', async () => {
    await mountLog()
    await answer(rows(), ['a'], 30)

    log.paging.current = 2
    await nextTick()
    expect(shownIds()).toEqual(['a'])

    await answer(rows(), ['z'], 30)
    expect(shownIds()).toEqual(['z'])
  })

  it('shows the failure of a first load, also while it is repeated', async () => {
    await mountLog()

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
    await mountLog()
    await answer(rows(), ['a'])

    await fail(rows())

    expect(shownIds()).toEqual(['a'])
    expect(log.state.value).toBe('list')
    expect(log.loadFailure.value).toBeNull()
  })

  it('shows the failure of a new query instead of the rows of the old one', async () => {
    await mountLog()
    await answer(rows(), ['a'])
    filter.name = '['
    await nextTick()

    await fail(rows())

    expect(log.state.value).toBe('failed')
    expect(shownIds()).toEqual([])
    expect(log.result.value).toBeNull()

    filter.name = ''
    await nextTick()
    expect(log.state.value).toBe('loading')
  })

  it('counts the failed entries of what the log asks for', async () => {
    await mountLog()
    filter.name = 'x'
    await nextTick()

    expect(count().query).toEqual({ labels: [{ name: 'name', value: 'x' }], failed: true, page: 1, size: 1 })
    expect(log.failedCount.value).toBeUndefined()

    await answer(count(), ['x'], 5)
    expect(log.failedCount.value).toBe(5)
  })

  it('does not count for a log without Only failed', async () => {
    await mountLog({})

    expect(api.countRequests()).toHaveLength(0)
    expect(api.rowRequests()).toHaveLength(1)
  })

  it('keeps the count until the one of a new filter is there, and drops it if that fails', async () => {
    await mountLog()
    await answer(count(), ['x'], 5)

    filter.name = 'x'
    await nextTick()
    expect(log.failedCount.value).toBe(5)

    await fail(count())
    expect(log.failedCount.value).toBeUndefined()
  })

  it('takes the total of the log as count while Only failed is on, without a second request', async () => {
    await mountLog()
    await answer(count(), ['x'], 5)
    const counted = api.countRequests().length

    filter.failed = true
    await nextTick()

    expect(count().close).toHaveBeenCalledOnce()
    expect(api.countRequests()).toHaveLength(counted)
    expect(rows().query.failed).toBe(true)
    expect(log.failedCount.value).toBe(5)

    await answer(rows(), ['a'], 7)
    expect(log.failedCount.value).toBe(7)

    filter.failed = false
    await nextTick()
    expect(api.countRequests()).toHaveLength(counted + 1)
    expect(rows().query.failed).toBeUndefined()
    expect(log.failedCount.value).toBe(7)
  })

  it('drops the count if the log fails to load while Only failed is on', async () => {
    await mountLog()
    filter.failed = true
    await nextTick()
    await answer(rows(), ['a'], 7)

    filter.name = '['
    await nextTick()
    await fail(rows())

    expect(log.failedCount.value).toBeUndefined()
  })

  it('starts on page 1 after Only failed is switched on or off', async () => {
    await mountLog()

    log.paging.current = 3
    await nextTick()
    filter.failed = true
    await nextTick()
    expect(rows().query.page).toBe(1)

    log.paging.current = 2
    await nextTick()
    filter.failed = false
    await nextTick()
    expect(rows().query.page).toBe(1)
  })

  it('pauses the count together with the log', async () => {
    await mountLog()
    await answer(rows(), ['a'])
    await answer(count(), ['x'], 5)
    const sent = api.requests.length

    log.togglePause()
    await nextTick()

    expect(rows().close).toHaveBeenCalledOnce()
    expect(count().close).toHaveBeenCalledOnce()
    expect(api.requests).toHaveLength(sent)

    log.togglePause()
    await nextTick()

    expect(api.requests).toHaveLength(sent + 2)
    expect(log.failedCount.value).toBe(5)
    expect(shownIds()).toEqual(['a'])
  })

  describe('with the pause of another request', () => {
    // what a view with a log and something beside it that loads other events (the bars of a job) does
    it('is paused and resumed by it, and is the pause that the log shows', async () => {
      const pause = useLogPause()
      await mountLog({ countFailed: true, pause })
      await answer(rows(), ['a'])
      const sent = api.requests.length

      pause.toggle()
      await nextTick()

      expect(log.paused.value).toBe(true)
      expect(rows().close).toHaveBeenCalledOnce()
      expect(api.requests).toHaveLength(sent)

      log.togglePause()
      await nextTick()

      expect(pause.paused.value).toBe(false)
      expect(api.requests.length).toBeGreaterThan(sent)
    })

    it('ends the pause for the other request too when the filter changes', async () => {
      const pause = useLogPause()
      await mountLog({ countFailed: true, pause })
      await answer(rows(), ['a'])
      pause.toggle()
      await nextTick()

      filter.failed = true
      await nextTick()

      expect(pause.paused.value).toBe(false)
    })

    it('has a pause of its own without one, which nothing else shares', async () => {
      await mountLog()
      await answer(rows(), ['a'])

      log.togglePause()
      await nextTick()

      expect(log.paused.value).toBe(true)
      expect(useLogPause().paused.value).toBe(false)
    })
  })
})
