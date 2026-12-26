import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { searchKeyOf } from './search-key'
import { resetSearchMemory } from './search-memory'
import type { SearchAnswer, SearchResultItem } from './search'

const connected = ref(true)
const activeTab = ref<number | null>(1)
const openTabs = ref([{ id: 1 }, { id: 2 }])
const fetchMock = vi.fn()

vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ref(name) }))
vi.mock('@/composables/connection', () => ({ useConnection: () => ({ isConnected: connected, monitoredFetch: (...args: unknown[]) => fetchMock(...args) }) }))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: activeTab, tabs: openTabs }) }))

import { useSearch } from './use-search'

// results of the mock API: the names of a group are `<group>0`, `<group>1`, ...
const topic = (name: string): SearchResultItem =>
  ({ type: 'Kafka', title: `Topic ${name}`, domain: 'Orders', fragments: [], params: { type: 'kafka', service: 'Orders', topic: name } })
const keyOf = (name: string) => searchKeyOf({ kind: 'entry', protocol: 'kafka', service: 'Orders', name })

const found: Record<string, number> = { recorded: 30, defined: 3, files: 0 }

function answerFor(url: string): SearchAnswer {
  const params = new URL(url, 'http://dashboard').searchParams
  const group = params.get('group')!
  const limit = Number(params.get('limit'))
  const from = limit * Number(params.get('index') ?? 0)
  const total = params.get('protocol') === 'mqtt' ? 0 : found[group]
  const names = Array.from({ length: Math.max(0, Math.min(limit, total - from)) }, (_, i) => `${group}${from + i}`)
  return {
    results: names.length ? names.map(topic) : null,
    total,
    facets: {
      group: Object.entries(found).map(([value, count]) => ({ value, count: params.get('protocol') === 'mqtt' ? 0 : count })),
      protocol: [{ value: 'kafka', count: 33 }, { value: 'mqtt', count: 2 }],
    },
  }
}

const response = (body: unknown, status = 200) =>
  Promise.resolve({ ok: status < 400, status, statusText: `status ${status}`, json: () => Promise.resolve(body) })

const asked = () => fetchMock.mock.calls.map(([url]) => String(url))
const askedFor = (group: string) => asked().filter(url => url.includes(`group=${group}`))

describe('useSearch', () => {
  let router: Router
  let wrapper: VueWrapper | undefined
  let search: ReturnType<typeof useSearch>

  async function open(url: string) {
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        search = useSearch()
        return () => null
      },
    }), { global: { plugins: [router] } })
    await flushPromises()
  }

  const address = () => router.currentRoute.value.query
  const key = async (name: string, init: KeyboardEventInit = {}) => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true, ...init }))
    await flushPromises()
  }
  const typed = async (text: string) => {
    search.inputText.value = text
    await flushPromises()
  }

  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    resetSearchMemory()
    connected.value = true
    activeTab.value = 1
    openTabs.value = [{ id: 1 }, { id: 2 }]
    vi.clearAllMocks()
    fetchMock.mockImplementation(url => response(answerFor(String(url))))
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/search', component: { template: '<div />' } }, { path: '/', component: { template: '<div />' } }] })
    // the first navigation replaces the start location, so Back from the search leads to the start page
    await router.push('/')
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    vi.useRealTimers()
  })

  describe('the address', () => {
    it('gives the text to the input and the filters and the selection to the view', async () => {
      await open(`/search?q=pet&group=defined&protocol=kafka&selected=${encodeURIComponent(keyOf('defined1'))}`)

      expect(search.inputText.value).toBe('pet')
      expect(search.address.value).toEqual({ text: 'pet', group: 'defined', protocol: 'kafka', selected: keyOf('defined1') })
    })

    it('starts empty and asks for nothing', async () => {
      await open('/search')

      expect(search.state.value.kind).toBe('start')
      expect(fetchMock).not.toHaveBeenCalled()
    })

    it('follows Back with the text and the results', async () => {
      await open('/search?q=pet')
      await search.setGroup('files')
      await router.push('/search?q=order')
      await flushPromises()
      expect(search.inputText.value).toBe('order')

      router.back()
      await flushPromises()
      router.back()
      await flushPromises()

      expect(search.inputText.value).toBe('pet')
      expect(search.address.value.group).toBe('')
      expect(asked().slice(-1)[0]).toContain('q=pet')
    })
  })

  describe('All', () => {
    it('asks for the three groups at once, 6 results each', async () => {
      await open('/search?q=pet')

      expect(asked()).toHaveLength(3)
      for (const group of ['recorded', 'defined', 'files']) {
        expect(askedFor(group)).toEqual([`/api/search/query?q=pet&limit=6&group=${group}`])
      }
    })

    it('does not wait for a slow group before it asks for the others', async () => {
      fetchMock.mockImplementation(() => new Promise(() => undefined))

      await open('/search?q=pet')

      expect(fetchMock).toHaveBeenCalledTimes(3)
      expect(search.state.value.kind).toBe('searching')
    })

    it('lists the groups with their results and the number of all', async () => {
      await open('/search?q=pet')

      expect(search.sections.value.map(s => [s.group, s.rows.length, s.total, s.showAll])).toEqual([['recorded', 6, 30, true], ['defined', 3, 3, false]])
      expect(search.sections.value[0].rows[0]).toMatchObject({ key: keyOf('recorded0'), badge: 'Kafka', title: 'Topic recorded0' })
      expect(search.chips.value.map(c => [c.label, c.count, c.disabled])).toEqual([['All', 33, false], ['Recorded', 30, false], ['Defined', 3, false], ['Files', 0, true]])
      expect(search.protocols.value.map(p => p.value)).toEqual(['kafka', 'mqtt'])
      expect(search.state.value).toEqual({ kind: 'results', busy: false, dimmed: false })
    })

    it('searches with the protocol', async () => {
      await open('/search?q=pet&protocol=kafka')

      expect(asked().every(url => url.endsWith('&protocol=kafka'))).toBe(true)
    })

    it('fails if one group fails', async () => {
      fetchMock.mockImplementation(url => String(url).includes('group=defined') ? response({ message: 'index closed' }, 500) : response(answerFor(String(url))))

      await open('/search?q=pet')

      expect(search.state.value).toEqual({ kind: 'failed', reason: 'index closed' })
    })
  })

  describe('a chip', () => {
    it('asks for its group only, 20 results', async () => {
      await open('/search?q=pet&group=recorded')

      expect(asked()).toEqual(['/api/search/query?q=pet&limit=20&group=recorded'])
      expect(search.sections.value).toHaveLength(1)
      expect(search.sections.value[0]).toMatchObject({ group: 'recorded', total: 30, hasMore: true })
      expect(search.sections.value[0].rows).toHaveLength(20)
    })

    it('loads the next page and lists it after the first', async () => {
      await open('/search?q=pet&group=recorded')

      await search.loadMore()

      expect(asked().slice(-1)[0]).toBe('/api/search/query?q=pet&limit=20&index=1&group=recorded')
      expect(search.sections.value[0].rows.map(r => r.title).slice(19, 21)).toEqual(['Topic recorded19', 'Topic recorded20'])
      expect(search.sections.value[0]).toMatchObject({ hasMore: false })
      expect(search.sections.value[0].rows).toHaveLength(30)
    })

    it('loads no page twice at once', async () => {
      await open('/search?q=pet&group=recorded')

      await Promise.all([search.loadMore(), search.loadMore()])

      expect(asked().filter(url => url.includes('index=1'))).toHaveLength(1)
    })

    it('keeps the loaded results if the next page fails, and says so', async () => {
      await open('/search?q=pet&group=recorded')
      fetchMock.mockImplementation(() => response({ message: 'index closed' }, 500))

      await search.loadMore()

      expect(search.sections.value[0].rows).toHaveLength(20)
      expect(search.loadMoreFailure.value).toBe('index closed')
      fetchMock.mockImplementation(url => response(answerFor(String(url))))
      await search.loadMore()
      expect(search.loadMoreFailure.value).toBeUndefined()
      expect(search.sections.value[0].rows).toHaveLength(30)
    })

    it('has nothing to load in All', async () => {
      await open('/search?q=pet')

      await search.loadMore()

      expect(asked()).toHaveLength(3)
    })

    it('goes to the chip with a push and keeps the selection', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)

      await search.setGroup('recorded')

      expect(address()).toEqual({ q: 'pet', group: 'recorded', selected: keyOf('recorded0') })
      router.back()
      await flushPromises()
      expect(address().group).toBeUndefined()
    })

    it('has the state of a filter without a match, which clearing leaves', async () => {
      await open('/search?q=pet&protocol=mqtt')

      expect(search.state.value).toEqual({ kind: 'filtered', title: 'No MQTT result' })

      await search.clearFilter()
      await flushPromises()

      expect(address()).toEqual({ q: 'pet' })
      expect(search.state.value.kind).toBe('results')
    })

    it('changes the protocol with a push and starts again', async () => {
      await open('/search?q=pet')

      await search.setProtocol('kafka')

      expect(address()).toEqual({ q: 'pet', protocol: 'kafka' })
      expect(asked()).toHaveLength(6)
    })
  })

  describe('typing', () => {
    it('searches 1 s after the last key', async () => {
      await open('/search')

      await typed('pet')
      vi.advanceTimersByTime(999)
      await flushPromises()
      expect(fetchMock).not.toHaveBeenCalled()

      vi.advanceTimersByTime(1)
      await flushPromises()
      expect(address().q).toBe('pet')
      expect(fetchMock).toHaveBeenCalledTimes(3)
    })

    it('waits another second after the next key', async () => {
      await open('/search')

      await typed('pet')
      vi.advanceTimersByTime(900)
      await typed('pets')
      vi.advanceTimersByTime(900)
      await flushPromises()
      expect(fetchMock).not.toHaveBeenCalled()

      vi.advanceTimersByTime(100)
      await flushPromises()
      expect(address().q).toBe('pets')
    })

    it('searches at once with Enter', async () => {
      await open('/search')
      await typed('pet')

      await search.searchNow()

      expect(address().q).toBe('pet')
      expect(fetchMock).toHaveBeenCalledTimes(3)
    })

    it('does not search for less than 3 characters, the start state is shown', async () => {
      await open('/search?q=pet')
      fetchMock.mockClear()

      await typed('pe')
      vi.advanceTimersByTime(1000)
      await flushPromises()

      expect(fetchMock).not.toHaveBeenCalled()
      expect(search.state.value.kind).toBe('start')
    })

    it('names what is wrong at once and asks for nothing', async () => {
      await open('/search')

      await typed('"pet')
      expect(search.state.value).toMatchObject({ kind: 'invalid', title: 'A quote is not closed' })
      vi.advanceTimersByTime(5000)
      await search.searchNow()

      expect(fetchMock).not.toHaveBeenCalled()
      expect(address().q).toBeUndefined()
    })

    it('searches when the text is complete', async () => {
      await open('/search')
      await typed('name:')
      expect(search.state.value).toMatchObject({ kind: 'invalid', title: '"name:" needs a value' })

      await typed('name:pet')
      vi.advanceTimersByTime(1000)
      await flushPromises()

      expect(address().q).toBe('name:pet')
      expect(fetchMock).toHaveBeenCalled()
    })

    it('clears the text and the results at once', async () => {
      await open('/search?q=pet')

      await search.clearText()

      expect(search.inputText.value).toBe('')
      expect(address().q).toBeUndefined()
      expect(search.state.value.kind).toBe('start')
    })

    it('takes the text out of the address at once when the user deletes all of it', async () => {
      await open('/search?q=pet')

      await typed('')

      expect(address().q).toBeUndefined()
      expect(search.state.value.kind).toBe('start')
    })

    it('does not add a history step if the text is the one of the address', async () => {
      await open('/search?q=pet')

      await typed('pets')
      await typed('pet')
      vi.advanceTimersByTime(1000)
      await flushPromises()

      router.back()
      await flushPromises()
      expect(router.currentRoute.value.path).toBe('/')
    })

    it('leaves the selected result with a new text, which asks for other results', async () => {
      await open(`/search?q=pet&group=defined&selected=${encodeURIComponent(keyOf('defined1'))}`)

      await typed('order')
      await search.searchNow()

      expect(address()).toEqual({ q: 'order', group: 'defined' })
      expect(search.selectedKey.value).toBeUndefined()
    })

    it('leaves the selected result when the text is cleared', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('defined1'))}`)

      await search.clearText()

      expect(address()).toEqual({})
    })

    it('searches for an example text', async () => {
      await open('/search')

      await search.searchFor('+statusCode:>=400')

      expect(search.inputText.value).toBe('+statusCode:>=400')
      expect(address().q).toBe('+statusCode:>=400')
    })
  })

  describe('Enter with the same text', () => {
    it('searches again, so that newer events are found', async () => {
      await open(`/search?q=pet&group=recorded&selected=${encodeURIComponent(keyOf('recorded1'))}`)
      found.recorded = 31
      try {
        await search.searchNow()
        await flushPromises()
      } finally {
        found.recorded = 30
      }

      expect(askedFor('recorded')).toHaveLength(2)
      expect(search.sections.value[0].total).toBe(31)
      expect(search.selectedKey.value).toBe(keyOf('recorded1'))
    })

    it('asks again after such a search failed, and not the memory of the tab', async () => {
      await open('/search?q=pet&group=recorded')
      fetchMock.mockImplementationOnce(() => response({ message: 'index closed' }, 500))
      await search.searchNow()
      expect(search.state.value).toEqual({ kind: 'failed', reason: 'index closed' })

      await search.retry()

      expect(askedFor('recorded')).toHaveLength(3)
      expect(search.state.value.kind).toBe('results')
    })

    it('asks for nothing while the text is too short', async () => {
      await open('/search?q=pe')
      await search.searchNow()

      expect(fetchMock).not.toHaveBeenCalled()
    })
  })

  describe('an answer that is overtaken', () => {
    it('is not shown, the answer of the newer search is', async () => {
      const slow: ((body: unknown) => void)[] = []
      fetchMock.mockImplementation(url => String(url).includes('q=old')
        ? new Promise(resolve => slow.push(body => resolve(response(body))))
        : response(answerFor(String(url))))
      await open('/search?q=old')
      expect(search.state.value.kind).toBe('searching')

      await router.push('/search?q=new')
      await flushPromises()
      expect(search.sections.value.length).toBeGreaterThan(0)
      const answer = { results: [topic('stale')], total: 1, facets: { group: [{ value: 'recorded', count: 1 }], protocol: [] } }
      slow.forEach(resolve => resolve(answer))
      await flushPromises()

      expect(search.sections.value.flatMap(s => s.rows.map(r => r.title))).not.toContain('Topic stale')
      expect(search.loading.value).toBe(false)
    })

    it('does not show the failure of an older search', async () => {
      let fail: (() => void) | undefined
      fetchMock.mockImplementation(url => String(url).includes('q=old')
        ? new Promise((_, reject) => { fail = () => reject(new TypeError('Failed to fetch')) })
        : response(answerFor(String(url))))
      await open('/search?q=old')

      await router.push('/search?q=new')
      await flushPromises()
      fail?.()
      await flushPromises()

      expect(search.state.value.kind).toBe('results')
    })

    it('does not append a page for another search', async () => {
      await open('/search?q=pet&group=recorded')
      let release: (() => void) | undefined
      fetchMock.mockImplementationOnce(() => new Promise(resolve => { release = () => resolve(response(answerFor('/api/search/query?q=pet&limit=20&index=1&group=recorded'))) }))
      const loading = search.loadMore()

      await router.push('/search?q=pets&group=recorded')
      await flushPromises()
      release?.()
      await loading
      await flushPromises()

      expect(search.sections.value[0].rows).toHaveLength(20)
      expect(search.sections.value[0].rows.map(r => r.title)).not.toContain('Topic recorded20')
    })
  })

  describe('searching and failing', () => {
    it('keeps the last results, dimmed, while it searches', async () => {
      await open('/search?q=pet')
      const results = search.sections.value
      fetchMock.mockImplementation(() => new Promise(() => undefined))

      await router.push('/search?q=pets')
      await flushPromises()

      expect(search.state.value).toEqual({ kind: 'results', busy: true, dimmed: true })
      expect(search.sections.value).toEqual(results)
    })

    it('says that the query cannot be read after a 400', async () => {
      fetchMock.mockImplementation(() => response({ message: 'parse error' }, 400))

      await open('/search?q=pet')

      expect(search.state.value).toEqual({ kind: 'invalid', title: "The query can't be read" })
    })

    it('tries again with the same address', async () => {
      fetchMock.mockImplementation(() => response({ message: 'index closed' }, 500))
      await open('/search?q=pet')
      expect(search.state.value.kind).toBe('failed')
      fetchMock.mockImplementation(url => response(answerFor(String(url))))

      await search.retry()

      expect(search.state.value.kind).toBe('results')
    })

    it('reads a failure that is no JSON as its status', async () => {
      fetchMock.mockImplementation(() => Promise.resolve({ ok: false, status: 502, statusText: 'Bad Gateway', json: () => Promise.reject(new SyntaxError('x')) }))

      await open('/search?q=pet')

      expect(search.state.value).toEqual({ kind: 'failed', reason: '502 Bad Gateway' })
    })

    it('shows the reason of a request that never arrived', async () => {
      fetchMock.mockImplementation(() => Promise.reject(new TypeError('Failed to fetch')))

      await open('/search?q=pet')

      expect(search.state.value).toEqual({ kind: 'failed', reason: 'Failed to fetch' })
    })

    it('keeps the results and dims them while the connection is lost', async () => {
      await open('/search?q=pet')
      connected.value = false
      fetchMock.mockImplementation(() => Promise.reject(new TypeError('Failed to fetch')))

      await router.push('/search?q=pets')
      await flushPromises()

      expect(search.state.value).toEqual({ kind: 'results', busy: false, dimmed: true })
      expect(search.sections.value.length).toBeGreaterThan(0)
    })
  })

  describe('the memory of the tab', () => {
    it('shows the results again without a request when the view is mounted again for the same address', async () => {
      await open('/search?q=pet&group=recorded')
      await search.loadMore()
      search.rememberScroll(240)
      wrapper!.unmount()
      fetchMock.mockClear()

      await open('/search?q=pet&group=recorded&selected=x')

      expect(fetchMock).not.toHaveBeenCalled()
      expect(search.sections.value[0].rows).toHaveLength(30)
      expect(search.scrollTop.value).toBe(240)
    })

    it('searches again for another address', async () => {
      await open('/search?q=pet')
      wrapper!.unmount()
      fetchMock.mockClear()

      await open('/search?q=pets')

      expect(fetchMock).toHaveBeenCalledTimes(3)
      expect(search.scrollTop.value).toBe(0)
    })

    it('belongs to the tab: another tab searches again', async () => {
      await open('/search?q=pet')
      wrapper!.unmount()
      fetchMock.mockClear()
      activeTab.value = 2

      await open('/search?q=pet')

      expect(fetchMock).toHaveBeenCalledTimes(3)
    })

    it('shows what the tab remembers when the view stays mounted and another Search tab is activated', async () => {
      await open('/search?q=pet')
      activeTab.value = 2
      await router.push('/search?q=order')
      await flushPromises()
      fetchMock.mockClear()

      activeTab.value = 1
      await router.push('/search?q=pet')
      await flushPromises()

      expect(fetchMock).not.toHaveBeenCalled()
      expect(search.sections.value.length).toBeGreaterThan(0)
    })

    it('does not remember an answer that arrives after its tab was closed', async () => {
      let answer: (() => void) | undefined
      fetchMock.mockImplementation(url => new Promise(resolve => { answer = () => resolve(response(answerFor(String(url)))) }))
      await open('/search?q=pet&group=recorded')
      wrapper!.unmount()
      openTabs.value = [{ id: 2 }]

      answer?.()
      await flushPromises()
      fetchMock.mockImplementation(url => response(answerFor(String(url))))
      fetchMock.mockClear()
      // the next tab gets the id of the closed one
      openTabs.value = [{ id: 1 }, { id: 2 }]
      await open('/search?q=pet&group=recorded')

      expect(fetchMock).toHaveBeenCalledTimes(1)
    })

    it('does not remember a search that failed', async () => {
      fetchMock.mockImplementation(() => response({ message: 'index closed' }, 500))
      await open('/search?q=pet')
      wrapper!.unmount()
      fetchMock.mockClear()
      fetchMock.mockImplementation(url => response(answerFor(String(url))))

      await open('/search?q=pet')

      expect(fetchMock).toHaveBeenCalledTimes(3)
    })
  })

  describe('the selection', () => {
    const list = ['recorded0', 'recorded1', 'recorded2', 'recorded3', 'recorded4', 'recorded5', 'defined0', 'defined1', 'defined2']

    it('knows the selected result, its target and its item', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('defined1'))}`)

      expect(search.selectedKey.value).toBe(keyOf('defined1'))
      expect(search.selectedTarget.value).toEqual({ kind: 'entry', protocol: 'kafka', service: 'Orders', name: 'defined1' })
      expect(search.selectedItem.value?.title).toBe('Topic defined1')
    })

    it('has a target for a result that is not on the page, but no item', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded17'))}`)

      expect(search.selectedTarget.value?.kind).toBe('entry')
      expect(search.selectedItem.value).toBeUndefined()
    })

    it('has no target for a key that was edited', async () => {
      await open('/search?q=pet&selected=nonsense')

      expect(search.selectedKey.value).toBe('nonsense')
      expect(search.selectedTarget.value).toBeUndefined()
    })

    it('replaces the history step, which a click on a result does', async () => {
      await open('/search?q=pet')

      await search.select(keyOf('recorded2'))

      expect(address().selected).toBe(keyOf('recorded2'))
      router.back()
      await flushPromises()
      expect(router.currentRoute.value.path).toBe('/')
    })

    it('leaves the selection with Escape or select none', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded2'))}`)

      await search.select(undefined)

      expect(address()).toEqual({ q: 'pet' })
    })

    it('numbers the keys in the order they are shown, over the groups', async () => {
      await open('/search?q=pet')

      expect(search.keys.value).toEqual(list.map(keyOf))
    })

    it('goes to the neighbours in that order, across the groups', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded5'))}`)

      expect(search.neighbours.value).toEqual({ previous: true, next: true })
      await search.step('next')
      expect(address().selected).toBe(keyOf('defined0'))
      await search.step('previous')
      await search.step('previous')
      expect(address().selected).toBe(keyOf('recorded4'))
    })

    it('stops at the ends of the list', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)
      expect(search.neighbours.value).toEqual({ previous: false, next: true })

      await search.step('previous')
      expect(address().selected).toBe(keyOf('recorded0'))

      await search.select(keyOf('defined2'))
      expect(search.neighbours.value).toEqual({ previous: true, next: false })
    })

    it('has no neighbours for a result that is not in the list, so Previous and Next are disabled', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded17'))}`)

      expect(search.neighbours.value).toEqual({ previous: false, next: false })
      await search.step('next')
      expect(address().selected).toBe(keyOf('recorded17'))
    })

    it('has no neighbours without a selection', async () => {
      await open('/search?q=pet')

      expect(search.neighbours.value).toEqual({ previous: false, next: false })
    })

    it('moves with the arrow keys, they stop at the ends', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)

      await key('ArrowDown')
      expect(address().selected).toBe(keyOf('recorded1'))
      await key('ArrowUp')
      await key('ArrowUp')
      expect(address().selected).toBe(keyOf('recorded0'))
    })

    it('closes the result with Escape', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)

      await key('Escape')

      expect(address().selected).toBeUndefined()
    })

    it('has no keys without a selection', async () => {
      await open('/search?q=pet')

      await key('ArrowDown')
      await key('Escape')

      expect(address()).toEqual({ q: 'pet' })
    })

    it('leaves the keys of a field to the field', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)
      const input = document.body.appendChild(document.createElement('input'))

      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      await flushPromises()

      expect(address().selected).toBe(keyOf('recorded0'))
      input.remove()
    })

    it('stops listening to the keys when the view goes away', async () => {
      await router.push(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded0'))}`)
      const view = defineComponent({ setup() { search = useSearch(); return () => null } })
      wrapper = mount(defineComponent({ data: () => ({ shown: true }), render() { return this.shown ? h(view) : null } }), { global: { plugins: [router] } })
      await flushPromises()
      expect(search.selectedKey.value).toBe(keyOf('recorded0'))

      await wrapper.setData({ shown: false })
      await key('ArrowDown')

      expect(address().selected).toBe(keyOf('recorded0'))
    })

    it('selects with a plain click, which is no navigation', async () => {
      await open('/search?q=pet')
      const click = new MouseEvent('click', { button: 0, cancelable: true })

      await search.onRowClick(click, keyOf('defined1'))

      expect(click.defaultPrevented).toBe(true)
      expect(address().selected).toBe(keyOf('defined1'))
    })

    it('leaves a click with Ctrl, Cmd or the middle button to the link of the row', async () => {
      await open('/search?q=pet')

      for (const init of [{ ctrlKey: true }, { metaKey: true }, { button: 1 }]) {
        const click = new MouseEvent('click', { button: 0, cancelable: true, ...init })
        await search.onRowClick(click, keyOf('defined1'))
        expect(click.defaultPrevented).toBe(false)
      }
      expect(address().selected).toBeUndefined()
    })

    it('does not select while text is selected', async () => {
      await open('/search?q=pet')
      vi.spyOn(window, 'getSelection').mockReturnValue({ toString: () => 'pe' } as Selection)

      await search.onRowClick(new MouseEvent('click', { button: 0, cancelable: true }), keyOf('defined1'))

      expect(address().selected).toBeUndefined()
      vi.restoreAllMocks()
    })

    it('has a location that selects a result and keeps the rest of the address, in this tab', async () => {
      await open('/search?q=pet&group=recorded')

      const location = search.selectionLocation(keyOf('recorded3')) as { query: Record<string, string>, hash: string, state: Record<string, unknown> }

      expect(location.query).toEqual({ q: 'pet', group: 'recorded', selected: keyOf('recorded3') })
      expect(location.state).toEqual({ dashboardTab: 1 })
    })

    // a sub tab or a line of the view on the right (#tab-configs, #L3) names a place in that result
    it('drops the hash of the result that is left, and keeps it for a filter', async () => {
      await open(`/search?q=pet&selected=${encodeURIComponent(keyOf('recorded2'))}#tab-configs`)

      await search.setGroup('recorded')
      expect(router.currentRoute.value.hash).toBe('#tab-configs')

      await search.select(keyOf('recorded3'))
      expect(router.currentRoute.value.hash).toBe('')
      expect((search.selectionLocation(keyOf('recorded4')) as { hash: string }).hash).toBe('')
    })
  })
})
