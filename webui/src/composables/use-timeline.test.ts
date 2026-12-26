import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const result = ref<{ items: ServiceEvent[], total: number } | null>(null)
const isLoading = ref(true)
const hasData = ref(false)
const error = ref<string | null>(null)
const connected = ref(true)
const refresh = vi.fn()
const getEvents = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getEvents, getConfigs: () => ({ data: ref([]), close: vi.fn() }) }), getMode: () => 'live' }),
  getRouteName: (name: string) => ref(name),
}))
vi.mock('@/composables/connection', () => ({ useConnection: () => ({ isConnected: connected }) }))

import { timelineWindow, useTimeline } from './use-timeline'

// Time of an event: `t(1500)` is 1.5 s after the base time.
const base = Date.parse('2026-02-14T10:00:00.000Z')

function event(id: string, ms: number, causedBy?: string, namespace = 'kafka', failure?: EventFailure): ServiceEvent {
  return {
    id, time: new Date(base + ms).toISOString(), traits: { namespace, type: 'message', name: 'Shop', topic: 'orders' },
    data: { topic: 'orders', key: { value: id } } as unknown as ServiceEvent['data'],
    ...(causedBy ? { causedBy } : {}), ...(failure ? { failure } : {}),
  }
}

const scriptError: EventFailure = { status: 'Script error', reason: 'x is not defined' }

// Newest first: A (a1 with the effects a2 and a3, which failed), B (b1 alone), C (c1 with the effect c2).
const chains = () => [
  event('a1', 3000), event('a2', 3010, 'a1', 'mqtt'), event('a3', 3020, 'a1', 'kafka', scriptError),
  event('b1', 2000),
  event('c1', 1000), event('c2', 1005, 'c1', 'mqtt'),
]

describe('useTimeline', () => {
  let router: Router
  let wrapper: VueWrapper
  let timeline: ReturnType<typeof useTimeline>

  async function mountTimeline(url = '/timeline') {
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        timeline = useTimeline(ref(null))
        return () => null
      },
    }), { global: { plugins: [router] } })
    await flushPromises()
  }

  const selected = () => router.currentRoute.value.query.event
  const load = (items: ServiceEvent[]) => { result.value = { items, total: items.length }; hasData.value = true; isLoading.value = false; error.value = null }
  const key = async (name: string) => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true }))
    await flushPromises()
  }

  beforeEach(() => {
    localStorage.clear()
    result.value = null
    isLoading.value = true
    hasData.value = false
    error.value = null
    connected.value = true
    vi.clearAllMocks()
    getEvents.mockImplementation(() => ({ data: result, isLoading, hasData, error, refresh, close: vi.fn() }))
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/timeline', component: { template: '<div/>' } }] })
  })
  afterEach(() => wrapper.unmount())

  it('asks for the newest events once, the chains are built here', async () => {
    await mountTimeline()

    expect(getEvents).toHaveBeenCalledTimes(1)
    expect(getEvents).toHaveBeenCalledWith({ labels: [], page: 1, size: timelineWindow })
  })

  describe('state', () => {
    it('is loading until the events have arrived, also for a link to an event', async () => {
      await mountTimeline('/timeline?event=a2')

      expect(timeline.state.value).toBe('loading')
      expect(timeline.selectedChain.value).toBeUndefined()
    })

    it('is failed with the reason and Try again while there is nothing to show', async () => {
      error.value = 'Error: Bad Gateway: upstream down'
      await mountTimeline()

      expect(timeline.state.value).toBe('failed')
      expect(timeline.loadFailure.value).toBe('Bad Gateway: upstream down')

      timeline.retry()
      expect(refresh).toHaveBeenCalled()
    })

    it('keeps the chains when a reload fails and names the reason above them', async () => {
      load(chains())
      await mountTimeline()

      error.value = 'Error: Internal Server Error: boom'
      await nextTick()

      expect(timeline.state.value).toBe('list')
      expect(timeline.pageOfRoots.value).toHaveLength(3)
      expect(timeline.loadFailure.value).toBeNull()
      expect(timeline.reloadFailure.value).toBe('Internal Server Error: boom')
    })

    it('has no notice for a failed reload while the connection is lost', async () => {
      load(chains())
      await mountTimeline()

      connected.value = false
      error.value = 'Error: Internal Server Error: boom'
      await nextTick()

      expect(timeline.state.value).toBe('list')
      expect(timeline.reloadFailure.value).toBeNull()
    })

    it('is empty without events', async () => {
      load([])
      await mountTimeline()

      expect(timeline.state.value).toBe('empty')
    })

    it('is nothing-failed for Only failed alone, no-match for everything else', async () => {
      load([event('b1', 2000), event('c1', 1000), event('c2', 1005, 'c1', 'mqtt')])
      await mountTimeline()

      timeline.filter.onlyFailed = true
      expect(timeline.state.value).toBe('nothing-failed')

      timeline.filter.withEffects = true
      expect(timeline.state.value).toBe('no-match')

      timeline.filter.onlyFailed = false
      timeline.filter.protocols = ['ldap']
      expect(timeline.state.value).toBe('no-match')
    })

    it('is empty and not nothing-failed when there are no events at all, whatever the filter says', async () => {
      load([])
      await mountTimeline()

      timeline.filter.onlyFailed = true
      timeline.filter.withEffects = true

      expect(timeline.state.value).toBe('empty')
    })

    it('Clear filter resets all three filters', async () => {
      load(chains())
      await mountTimeline()
      timeline.filter.onlyFailed = true
      timeline.filter.withEffects = true
      timeline.toggleProtocol('mqtt')

      timeline.clearFilter()

      expect(timeline.filter).toEqual({ onlyFailed: false, withEffects: false, protocols: [] })
    })
  })

  describe('chains', () => {
    it('counts the failed chains with the other filters, none while loading', async () => {
      await mountTimeline()
      expect(timeline.failedCount.value).toBeUndefined()

      load(chains())
      await nextTick()
      expect(timeline.failedCount.value).toBe(1)

      timeline.filter.protocols = ['http']
      expect(timeline.failedCount.value).toBe(0)
    })

    it('pages over the chains and lists the chains of the current page', async () => {
      localStorage.setItem('page_size', '2')
      load(chains())
      await mountTimeline()

      expect(timeline.chains.value).toHaveLength(3)
      expect(timeline.pageOfRoots.value.map(chain => chain.root.event.id)).toEqual(['a1', 'b1'])

      timeline.paging.current = 2
      expect(timeline.pageOfRoots.value.map(chain => chain.root.event.id)).toEqual(['c1'])
    })

    it('takes a protocol into the filter and out of it again', async () => {
      load(chains())
      await mountTimeline()

      timeline.toggleProtocol('mqtt')
      expect(timeline.filter.protocols).toEqual(['mqtt'])
      expect(timeline.chains.value.map(chain => chain.root.event.id)).toEqual(['a1', 'c1'])

      timeline.toggleProtocol('mqtt')
      expect(timeline.filter.protocols).toEqual([])
      expect(timeline.chains.value).toHaveLength(3)
    })

    it('goes back to page 1 when a filter changes', async () => {
      localStorage.setItem('page_size', '1')
      load(chains())
      await mountTimeline()
      timeline.paging.current = 3

      timeline.filter.withEffects = true

      expect(timeline.paging.current).toBe(1)
    })
  })

  describe('paging', () => {
    beforeEach(() => {
      localStorage.setItem('page_size', '1')
      load(chains())
    })

    it('starts on page 1 with another page size', async () => {
      await mountTimeline()
      timeline.paging.current = 3

      timeline.paging.size = 2

      expect(timeline.paging.current).toBe(1)
      expect(timeline.pageOfRoots.value.map(chain => chain.root.event.id)).toEqual(['a1', 'b1'])
    })

    it('never lies beyond the last page when a live update leaves fewer chains', async () => {
      await mountTimeline()
      timeline.paging.current = 3

      load(chains().slice(0, 4))
      await nextTick()

      expect(timeline.paging.current).toBe(2)
      expect(timeline.pageOfRoots.value.map(chain => chain.root.event.id)).toEqual(['b1'])
    })

    it('stays on page 1 when there is no chain at all', async () => {
      await mountTimeline()

      load([])
      await nextTick()

      expect(timeline.paging.current).toBe(1)
    })
  })

  describe('selection', () => {
    beforeEach(() => {
      localStorage.setItem('page_size', '1')
      load(chains())
    })

    it('opens the page of the chain of a direct link to a root', async () => {
      await mountTimeline('/timeline?event=c1')

      expect(timeline.paging.current).toBe(3)
      expect(timeline.markedId.value).toBe('c1')
    })

    it('opens the page of the chain of a direct link to an effect, which stays the selected event', async () => {
      await mountTimeline('/timeline?event=c2')

      expect(timeline.paging.current).toBe(3)
      expect(timeline.markedId.value).toBe('c1')
      expect(timeline.selectedEvent.value?.id).toBe('c2')
      expect(timeline.selectedChain.value?.root.event.id).toBe('c1')
    })

    it('opens the page of a link that arrives before the events do', async () => {
      result.value = null
      hasData.value = false
      isLoading.value = true
      await mountTimeline('/timeline?event=c1')
      expect(timeline.paging.current).toBe(1)

      load(chains())
      await flushPromises()

      expect(timeline.paging.current).toBe(3)
    })

    it('goes on to the next page and the previous one with Older and Newer, selecting the default event of the chain', async () => {
      await mountTimeline('/timeline?event=a2')
      expect(timeline.neighbours.value).toEqual({ newer: false, older: true })

      timeline.selectNeighbour('older')
      await flushPromises()
      expect(selected()).toBe('b1')
      expect(timeline.paging.current).toBe(2)

      timeline.selectNeighbour('older')
      await flushPromises()
      expect(selected()).toBe('c1')
      expect(timeline.paging.current).toBe(3)
      expect(timeline.neighbours.value).toEqual({ newer: true, older: false })

      timeline.selectNeighbour('newer')
      await flushPromises()
      expect(selected()).toBe('b1')
      expect(timeline.paging.current).toBe(2)

      timeline.selectNeighbour('newer')
      await flushPromises()
      // the first failed event of the chain, not its root
      expect(selected()).toBe('a3')
      expect(timeline.paging.current).toBe(1)
    })

    it('steps with the arrow keys', async () => {
      await mountTimeline('/timeline?event=b1')

      await key('ArrowDown')
      expect(selected()).toBe('c1')
      expect(timeline.paging.current).toBe(3)

      await key('ArrowUp')
      expect(selected()).toBe('b1')
      expect(timeline.paging.current).toBe(2)
    })

    it('keeps the page when a live update brings a new chain', async () => {
      await mountTimeline('/timeline?event=c1')
      expect(timeline.paging.current).toBe(3)

      load([event('n1', 4000), ...chains()])
      await flushPromises()

      expect(timeline.paging.current).toBe(3)
      expect(selected()).toBe('c1')
      expect(timeline.markedId.value).toBe('c1')
    })

    it('keeps the page when the user looks at another one', async () => {
      await mountTimeline('/timeline?event=c1')

      timeline.paging.current = 1
      await flushPromises()

      expect(timeline.paging.current).toBe(1)
      expect(timeline.selectedChain.value?.root.event.id).toBe('c1')
    })

    it('stays on its page when another event of the open chain is selected, after the user paged away', async () => {
      await mountTimeline('/timeline?event=a1')
      timeline.paging.current = 2

      await timeline.onRowClick(new MouseEvent('click', { button: 0 }), 'a2')
      await flushPromises()

      expect(selected()).toBe('a2')
      expect(timeline.paging.current).toBe(2)
    })

    it('stays on its page when another event of the open chain is selected, after a live update pushed the chain to the next page', async () => {
      await mountTimeline('/timeline?event=a1')

      load([event('n1', 4000), ...chains()])
      await flushPromises()
      await timeline.onRowClick(new MouseEvent('click', { button: 0 }), 'a2')
      await flushPromises()

      expect(timeline.paging.current).toBe(1)
      expect(timeline.markedId.value).toBe('a1')
    })

    it('does not follow the selection of a link a second time', async () => {
      await mountTimeline('/timeline?event=c1')
      timeline.paging.current = 1

      await timeline.select('c2')
      await flushPromises()
      load([event('n1', 4000), ...chains()])
      await flushPromises()

      expect(timeline.paging.current).toBe(1)
    })

    it('selects the default event when the chain that is already open is clicked', async () => {
      await mountTimeline('/timeline?event=a2')

      await timeline.onChainClick(new MouseEvent('click', { button: 0 }), 'a1')

      expect(selected()).toBe('a3')
    })

    it('selects the root of a chain without a failure', async () => {
      await mountTimeline()

      await timeline.onChainClick(new MouseEvent('click', { button: 0 }), 'c1')

      expect(selected()).toBe('c1')
    })

    it('keeps the selected chain when a filter hides it, without marking an entry', async () => {
      await mountTimeline('/timeline?event=b1')

      timeline.filter.withEffects = true

      expect(timeline.selectedChain.value?.root.event.id).toBe('b1')
      expect(timeline.markedId.value).toBeUndefined()
      expect(timeline.neighbours.value).toEqual({ newer: false, older: false })
    })

    it('selects the first entry with an arrow key while the selected chain is hidden', async () => {
      await mountTimeline('/timeline?event=b1')
      timeline.filter.withEffects = true

      await key('ArrowDown')

      expect(selected()).toBe('a3')
    })

    it('has no chain for an event that drops out of the loaded events', async () => {
      await mountTimeline('/timeline?event=b1')
      expect(timeline.selectedChain.value).toBeDefined()

      load(chains().filter(e => e.id !== 'b1'))
      await nextTick()

      expect(timeline.state.value).toBe('list')
      expect(timeline.selectedChain.value).toBeUndefined()
      expect(timeline.selectedEvent.value).toBeUndefined()
    })

    it('shows an effect whose root is gone as a chain of its own', async () => {
      await mountTimeline('/timeline?event=c2')

      load(chains().filter(e => e.id !== 'c1'))
      await nextTick()

      expect(timeline.selectedChain.value?.root).toMatchObject({ event: { id: 'c2' }, missingCause: true })
    })

    it('names the entry of an effect by the root of its chain', async () => {
      await mountTimeline()

      expect(timeline.rootIdOf('a3')).toBe('a1')
      expect(timeline.rootIdOf('b1')).toBe('b1')
      expect(timeline.rootIdOf('gone')).toBeUndefined()
    })

    it('has no chain for an event that is not among the loaded ones', async () => {
      await mountTimeline('/timeline?event=gone')

      expect(timeline.selectedId.value).toBe('gone')
      expect(timeline.selectedChain.value).toBeUndefined()
    })

    it('closes the Protocols menu with Escape before the chain', async () => {
      await mountTimeline('/timeline?event=b1')
      timeline.protocolsOpen.value = true

      await key('Escape')
      expect(timeline.protocolsOpen.value).toBe(false)
      expect(selected()).toBe('b1')

      await key('Escape')
      expect(selected()).toBeUndefined()
    })
  })

  describe('Resume', () => {
    // the new answer after Resume starts without data, `fetch.ts` drops the cache entry of the old one
    async function pauseAndResume() {
      await mountTimeline('/timeline?refresh=5&event=b1')
      timeline.paging.current = 2
      timeline.togglePause()
      await nextTick()
      result.value = null
      hasData.value = false
      isLoading.value = true
      timeline.togglePause()
      await nextTick()
    }

    it('keeps the chains, the page and the chain on the right until the new answer is there', async () => {
      load(chains())
      await pauseAndResume()

      expect(timeline.state.value).toBe('list')
      expect(timeline.chains.value).toHaveLength(3)
      expect(timeline.selectedChain.value?.root.event.id).toBe('b1')
      expect(timeline.paging.current).toBe(2)
      expect(timeline.failedCount.value).toBe(1)
    })

    it('takes the new answer over when it arrives', async () => {
      load(chains())
      await pauseAndResume()

      load([event('n1', 4000), ...chains()])
      await nextTick()

      expect(timeline.chains.value).toHaveLength(4)
    })

    it('keeps the chains with the notice when the new answer fails', async () => {
      load(chains())
      await pauseAndResume()

      isLoading.value = false
      error.value = 'Error: Internal Server Error: boom'
      await nextTick()

      expect(timeline.state.value).toBe('list')
      expect(timeline.chains.value).toHaveLength(3)
      expect(timeline.loadFailure.value).toBeNull()
      expect(timeline.reloadFailure.value).toBe('Internal Server Error: boom')
    })
  })

  describe('Pause', () => {
    it('stays on when the page or the filter changes, a changed filter still starts on page 1', async () => {
      localStorage.setItem('page_size', '1')
      load(chains())
      await mountTimeline('/timeline?refresh=5')
      expect(timeline.canPause.value).toBe(true)
      timeline.togglePause()

      timeline.paging.current = 2
      await nextTick()
      expect(timeline.paused.value).toBe(true)

      timeline.filter.onlyFailed = true
      await nextTick()
      expect(timeline.paused.value).toBe(true)
      expect(timeline.paging.current).toBe(1)

      timeline.paging.size = 25
      await nextTick()
      expect(timeline.paused.value).toBe(true)
    })
  })
})
