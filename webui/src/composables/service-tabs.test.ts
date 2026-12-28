import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, ref, type Ref } from 'vue'
import { createMemoryHistory, createRouter, type RouteLocationNamedRaw } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { activeTabId, cutEdges, keptSubTab, isTabKey, panelElementId, scrollTowards, scrollToReveal, tabElementId, tabForKey, tabHash, useServiceTabs, type ServiceTab } from './service-tabs'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

const tabs: ServiceTab[] = [
  { id: 'paths', label: 'Paths', count: 12 },
  { id: 'requests', label: 'Requests' },
  { id: 'servers', label: 'Servers' },
]
const ids = tabs.map(t => t.id)

describe('tabHash', () => {
  it('is the hash a tab has had since the first dashboard: tab-<id>', () => {
    expect(tabHash('paths')).toBe('#tab-paths')
  })
})

describe('activeTabId', () => {
  it('is the tab of the hash', () => {
    expect(activeTabId('#tab-servers', tabs)).toBe('servers')
  })

  it.each(['', '#tab-unknown', '#servers', '#tab-'])('is the first tab for the hash "%s"', (hash) => {
    expect(activeTabId(hash, tabs)).toBe('paths')
  })

  it('is none without tabs', () => {
    expect(activeTabId('#tab-paths', [])).toBeUndefined()
  })

  // an entry of the list (its address has the hash of its own sub tabs) names the tab of its list
  it('is the tab the view asks for, whatever the hash says', () => {
    expect(activeTabId('#tab-servers', tabs, 'requests')).toBe('requests')
  })

  it.each(['unknown', undefined])('follows the hash when the view asks for %s', (requested) => {
    expect(activeTabId('#tab-servers', tabs, requested)).toBe('servers')
    expect(activeTabId('', tabs, requested)).toBe('paths')
  })
})

describe('keptSubTab', () => {
  const entryTabs = [{ id: 'messages' }, { id: 'partitions' }, { id: 'configs' }]

  // the next topic of the list shows the sub tab that the open one has, so the hash goes along
  it('is the hash of the sub tab that the next entry has too', () => {
    expect(keptSubTab('#tab-partitions', entryTabs)).toBe('#tab-partitions')
  })

  it('is none when the next entry has no such tab, it shows its first one', () => {
    expect(keptSubTab('#tab-partitions', [{ id: 'messages' }, { id: 'configs' }])).toBeUndefined()
  })

  it.each(['', '#', '#partitions', '#tab-unknown'])('is none for the hash "%s", which names no sub tab', (hash) => {
    expect(keptSubTab(hash, entryTabs)).toBeUndefined()
  })
})

describe('tabElementId and panelElementId', () => {
  it('differ between two rows that have a tab of the same name, like the service and its topic', () => {
    expect(tabElementId('service', 'messages')).not.toBe(tabElementId('topic', 'messages'))
    expect(panelElementId('service', 'messages')).not.toBe(panelElementId('topic', 'messages'))
  })

  it('differ between the tab and its panel and are free of the hash, so selecting a tab doesn\'t scroll to it', () => {
    expect(tabElementId('row', 'paths')).not.toBe(panelElementId('row', 'paths'))
    expect(tabElementId('row', 'paths')).not.toContain('#')
    expect(tabElementId('row', 'paths')).not.toBe(tabHash('paths').slice(1))
  })
})

describe('scrollToReveal', () => {
  // a row of 300 px, scrolled by 100 px: it shows 100 to 400, the fade is 20 px at each cut edge
  const row = { scrollLeft: 100, clientWidth: 300 }

  it('keeps the scroll position of a tab that is in view', () => {
    expect(scrollToReveal(row, { offsetLeft: 150, offsetWidth: 100 }, 20)).toBe(100)
  })

  it('scrolls to a tab beyond the right edge and leaves room for the fade', () => {
    expect(scrollToReveal(row, { offsetLeft: 450, offsetWidth: 80 }, 20)).toBe(450 + 80 + 20 - 300)
  })

  it('scrolls to a tab beyond the left edge and leaves room for the fade', () => {
    expect(scrollToReveal(row, { offsetLeft: 40, offsetWidth: 80 }, 20)).toBe(20)
  })

  it('scrolls a tab that touches the fade out of it', () => {
    expect(scrollToReveal(row, { offsetLeft: 110, offsetWidth: 80 }, 20)).toBe(90)
  })

  it('shows the start of the row for the first tab, where nothing is cut off', () => {
    expect(scrollToReveal(row, { offsetLeft: 0, offsetWidth: 80 }, 20)).toBe(0)
  })

  it('shows as much as fits when the tab is wider than the row', () => {
    expect(scrollToReveal(row, { offsetLeft: 150, offsetWidth: 500 }, 20)).toBe(130)
  })
})

describe('scrollTowards', () => {
  // a row of 300 px with 800 px of tabs, scrolled by 100 px
  const row = { scrollLeft: 100, clientWidth: 300, scrollWidth: 800 }

  it('moves by three quarters of the row, so the tab at the edge stays in view as a landmark', () => {
    expect(scrollTowards(row, 'end')).toBe(325)
    expect(scrollTowards({ ...row, scrollLeft: 400 }, 'start')).toBe(175)
  })

  it('stops at the ends of the row', () => {
    expect(scrollTowards({ ...row, scrollLeft: 400 }, 'end')).toBe(500)
    expect(scrollTowards(row, 'start')).toBe(0)
  })
})

describe('cutEdges', () => {
  it('cuts nothing off when the row fits', () => {
    expect(cutEdges({ scrollLeft: 0, clientWidth: 400, scrollWidth: 400 })).toEqual({ start: false, end: false })
  })

  it('cuts off the end of a row that is not scrolled', () => {
    expect(cutEdges({ scrollLeft: 0, clientWidth: 300, scrollWidth: 450 })).toEqual({ start: false, end: true })
  })

  it('cuts off both edges in the middle', () => {
    expect(cutEdges({ scrollLeft: 100, clientWidth: 300, scrollWidth: 450 })).toEqual({ start: true, end: true })
  })

  it('cuts off the start of a row scrolled to its end', () => {
    expect(cutEdges({ scrollLeft: 150, clientWidth: 300, scrollWidth: 450 })).toEqual({ start: true, end: false })
  })

  // the browser measures in fractions of a pixel
  it('ignores less than a pixel', () => {
    expect(cutEdges({ scrollLeft: 0.4, clientWidth: 300, scrollWidth: 300.6 })).toEqual({ start: false, end: false })
  })
})

describe('tabForKey', () => {
  it('moves to the next tab with ArrowRight and from the last to the first', () => {
    expect(tabForKey(ids, 'paths', 'ArrowRight')).toBe('requests')
    expect(tabForKey(ids, 'servers', 'ArrowRight')).toBe('paths')
  })

  it('moves to the previous tab with ArrowLeft and from the first to the last', () => {
    expect(tabForKey(ids, 'requests', 'ArrowLeft')).toBe('paths')
    expect(tabForKey(ids, 'paths', 'ArrowLeft')).toBe('servers')
  })

  it('goes to the first tab with Home and to the last with End', () => {
    expect(tabForKey(ids, 'requests', 'Home')).toBe('paths')
    expect(tabForKey(ids, 'requests', 'End')).toBe('servers')
  })

  it.each(['ArrowDown', 'Enter', 'a', 'Tab'])('leaves %s alone', (key) => {
    expect(tabForKey(ids, 'paths', key)).toBeUndefined()
  })
})

describe('isTabKey', () => {
  it('knows the keys that move the selection', () => {
    expect(['ArrowLeft', 'ArrowRight', 'Home', 'End'].every(isTabKey)).toBe(true)
    expect(['ArrowUp', 'Enter', 'Tab', 'toString'].some(isTabKey)).toBe(false)
  })
})

describe('useServiceTabs', () => {
  async function mountTabs(location: string, tabList: Ref<ServiceTab[]> = ref(tabs), entry?: { requested: string, serviceRoute: RouteLocationNamedRaw }) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: viewlessRoutes([{ path: '/service', name: 'service' }, { path: '/service/entry/:entry', name: 'entry' }]),
    })
    await router.push(location)
    let result!: ReturnType<typeof useServiceTabs>
    mount(defineComponent({
      setup() {
        result = useServiceTabs(() => tabList.value, 'request', entry?.requested, entry?.serviceRoute)
        return () => null
      },
    }), { global: { plugins: [router] } })
    return { router, tabs: result }
  }

  it('shows the tab of the hash of the address', async () => {
    const { tabs: result, router } = await mountTabs('/service#tab-requests')
    expect(result.activeId.value).toBe('requests')

    await router.replace({ hash: '#tab-servers' })
    expect(result.activeId.value).toBe('servers')
  })

  it('shows the first tab for an address without a hash', async () => {
    const { tabs: result } = await mountTabs('/service')

    expect(result.activeId.value).toBe('paths')
  })

  it('shows the first tab when the hash names a tab the service doesn\'t have (any more)', async () => {
    const list = ref(tabs)
    const { tabs: result } = await mountTabs('/service#tab-webhooks', list)
    expect(result.activeId.value).toBe('paths')

    list.value = [{ id: 'webhooks', label: 'Webhooks' }, ...tabs]
    expect(result.activeId.value).toBe('webhooks')
  })

  it('selects a tab by replacing the hash, so the back button leaves the service', async () => {
    const { tabs: result, router } = await mountTabs('/service')
    const push = vi.spyOn(router, 'push')

    result.select('servers')
    await flushPromises()

    expect(router.currentRoute.value.hash).toBe('#tab-servers')
    expect(push).not.toHaveBeenCalled()
  })

  // the hash of an entry belongs to its own sub tabs, so a tab of the service has to lead out of the entry
  describe('on the address of an entry', () => {
    const entry = { requested: 'paths', serviceRoute: { name: 'service' } }

    it('shows the tab of its list, whatever the hash says', async () => {
      const { tabs: result } = await mountTabs('/service/entry/pet#tab-servers', ref(tabs), entry)

      expect(result.activeId.value).toBe('paths')
    })

    it('leads to the service with the tab, as a step in the history so that back returns to the entry', async () => {
      const { tabs: result, router } = await mountTabs('/service/entry/pet#tab-servers', ref(tabs), entry)

      await result.select('servers')

      expect(router.currentRoute.value.fullPath).toBe('/service#tab-servers')
      await router.back()
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe('/service/entry/pet#tab-servers')
    })

    it('leads there with a key as well', async () => {
      const { tabs: result, router } = await mountTabs('/service/entry/pet', ref(tabs), entry)

      expect(await result.selectByKey('ArrowRight')).toBe('requests')

      expect(router.currentRoute.value.fullPath).toBe('/service#tab-requests')
    })
  })

  // the tabs of a view that has an address for each of them (the System view): the hash stays free for the content
  describe('with an address for each tab', () => {
    const addressed: ServiceTab[] = [
      { id: 'memory', label: 'Memory', to: { path: '/service' } },
      { id: 'startup', label: 'Startup', to: { path: '/service/entry/startup' } },
    ]

    it('leads to the address of the tab as a step in the history, without a hash', async () => {
      const { tabs: result, router } = await mountTabs('/service', ref(addressed), { requested: 'memory', serviceRoute: { name: 'service' } })

      await result.select('startup')

      expect(router.currentRoute.value.fullPath).toBe('/service/entry/startup')
      await router.back()
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe('/service')
    })

    it('leads there with a key, and shows the tab that the address stands for', async () => {
      const { tabs: result, router } = await mountTabs('/service', ref(addressed), { requested: 'memory', serviceRoute: { name: 'service' } })
      expect(result.activeId.value).toBe('memory')

      expect(await result.selectByKey('ArrowRight')).toBe('startup')

      expect(router.currentRoute.value.fullPath).toBe('/service/entry/startup')
    })

    it('leads to the address of the tab that is open, which can show something else (the overview instead of a store)', async () => {
      const { tabs: result, router } = await mountTabs('/service/entry/pet', ref(addressed), { requested: 'memory', serviceRoute: { name: 'service' } })

      await result.select('memory')

      expect(router.currentRoute.value.fullPath).toBe('/service')
    })
  })

  it('drops the selected row of the log and keeps the other parameters', async () => {
    const { tabs: result, router } = await mountTabs('/service?request=abc&refresh=5#tab-requests')

    result.select('servers')
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ refresh: '5' })
  })

  it('keeps the query of a view without a log of its own', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: viewlessRoutes([{ path: '/service', name: 'service' }]) })
    await router.push('/service?request=abc&refresh=5')
    let result!: ReturnType<typeof useServiceTabs>
    mount(defineComponent({ setup() { result = useServiceTabs(() => tabs, undefined); return () => null } }), { global: { plugins: [router] } })

    result.select('servers')
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ request: 'abc', refresh: '5' })
    expect(router.currentRoute.value.hash).toBe('#tab-servers')
  })

  it('selects the tab a key leads to and names it, for the view to focus it', async () => {
    const { tabs: result, router } = await mountTabs('/service#tab-paths')

    expect(await result.selectByKey('End')).toBe('servers')
    await flushPromises()
    expect(router.currentRoute.value.hash).toBe('#tab-servers')

    expect(await result.selectByKey('ArrowDown')).toBeUndefined()
    expect(router.currentRoute.value.hash).toBe('#tab-servers')
  })

  it('selects nothing by key while the service has no tabs', async () => {
    const { tabs: result, router } = await mountTabs('/service', ref([]))

    expect(await result.selectByKey('End')).toBeUndefined()
    expect(router.currentRoute.value.hash).toBe('')
  })
})
