import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref, type Ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { activeTabId, focusPendingTab, isTabKey, tabElementId, tabForKey, tabHash, useServiceTabs, type ServiceTab } from './service-tabs'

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
  async function mountTabs(location: string, tabList: Ref<ServiceTab[]> = ref(tabs)) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: viewlessRoutes([{ path: '/service', name: 'service' }]),
    })
    await router.push(location)
    let result!: ReturnType<typeof useServiceTabs>
    mount(defineComponent({
      setup() {
        result = useServiceTabs(() => tabList.value, 'request')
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

  it('drops the selected row of the log and keeps the other parameters', async () => {
    const { tabs: result, router } = await mountTabs('/service?request=abc&refresh=5#tab-requests')

    result.select('servers')
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ refresh: '5' })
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

  describe('focus after a key', () => {
    function addTab(id: string) {
      const tab = document.createElement('button')
      tab.id = tabElementId(id)
      document.body.append(tab)
      return tab
    }

    beforeEach(() => {
      vi.useFakeTimers()
    })

    afterEach(() => {
      vi.useRealTimers()
      document.body.innerHTML = ''
    })

    it('moves to the tab when it is there after the change', async () => {
      const { tabs: result } = await mountTabs('/service#tab-paths')
      const servers = addTab('servers')

      await result.selectByKey('End')

      expect(document.activeElement).toBe(servers)
    })

    // the dashboard mounts the view again for a new hash and shows the tabs once the service is loaded
    it('waits until the tab is there', async () => {
      const { tabs: result } = await mountTabs('/service#tab-paths')
      await result.selectByKey('End')

      const servers = addTab('servers')
      focusPendingTab()

      expect(document.activeElement).toBe(servers)
    })

    it('moves the focus only once', async () => {
      const { tabs: result } = await mountTabs('/service#tab-paths')
      const servers = addTab('servers')
      await result.selectByKey('End')
      const other = addTab('other')
      other.focus()

      focusPendingTab()

      expect(document.activeElement).toBe(other)
      expect(servers).not.toBe(other)
    })

    it('gives up when the tabs don\'t come back, a later view is not touched', async () => {
      const { tabs: result } = await mountTabs('/service#tab-paths')
      await result.selectByKey('End')

      vi.advanceTimersByTime(6000)
      const servers = addTab('servers')
      focusPendingTab()

      expect(document.activeElement).not.toBe(servers)
    })
  })
})
