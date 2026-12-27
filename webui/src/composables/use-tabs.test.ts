import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

// The tabs follow the router. The real router imports every view, so the test has its own, with the pages of
// one service: its overview, two paths and the Configs page.
let router: Router

vi.mock('@/router', () => ({ useRouter: () => router, default: {} }))
vi.mock('@/composables/route-title', () => ({ routeTitle: () => 'Dashboard - Page' }))
vi.mock('@/composables/route-label', () => ({ routeLabel: () => undefined, routeMethod: () => undefined }))

const page = { template: '<div />' }
const live = { mode: 'live' }

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/dashboard', name: 'dashboard', component: page, meta: live },
      { path: '/dashboard/service', name: 'service', component: page, meta: live },
      { path: '/dashboard/service/pet', name: 'pet', component: page, meta: live },
      { path: '/dashboard/service/store', name: 'store', component: page, meta: live },
      { path: '/dashboard/configs', name: 'configs', component: page, meta: live },
      { path: '/dashboard/search', name: 'search', component: page, meta: live },
    ].map(r => ({ ...r, children: [], meta: r.meta })),
  })
}

async function useTabs() {
  const { useTabs } = await import('./use-tabs')
  return useTabs()
}

const paths = (tabs: { path: string }[]) => tabs.map(t => t.path)

describe('useTabs', () => {
  beforeEach(async () => {
    vi.resetModules()
    localStorage.clear()
    router = createTestRouter()
    await router.push('/dashboard/service')
    await router.isReady()
  })

  afterEach(() => localStorage.clear())

  it('shows the page of the router in the active tab', async () => {
    const tabs = await useTabs()

    await router.push('/dashboard/configs')

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/configs'])
  })

  describe('a click in a list that names its tab', () => {
    async function twoTabsOnTheService() {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/service/pet')
      const [list, entry] = tabs.tabs.value.map(t => t.id)
      // the user is in the tab of the list, which shows the service
      tabs.activate(list)
      await router.push('/dashboard/service')
      return { tabs, list, entry }
    }

    it('stays in the tab of the list although another tab shows the entry', async () => {
      const { tabs, list } = await twoTabsOnTheService()

      await router.push({ path: '/dashboard/service/pet', state: { dashboardTab: list } })

      expect(tabs.activeId.value).toBe(list)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/pet', '/dashboard/service/pet'])
    })

    it('stays in the tab when the entry gives way to the service that another tab shows', async () => {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/service/pet')
      const [other, mine] = tabs.tabs.value.map(t => t.id)

      await router.replace({ path: '/dashboard/service', state: { dashboardTab: mine } })

      expect(tabs.activeId.value).toBe(mine)
      expect(other).not.toBe(mine)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/service'])
    })

    it('stays in the tab with Back and Forward, which bring the state of the history entry', async () => {
      const { tabs, list } = await twoTabsOnTheService()
      await router.push({ path: '/dashboard/service/pet', state: { dashboardTab: list } })
      await router.push({ path: '/dashboard/service/store', state: { dashboardTab: list } })
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/store', '/dashboard/service/pet'])

      router.back()
      await vi.waitFor(() => expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/pet', '/dashboard/service/pet']))
      expect(tabs.activeId.value).toBe(list)

      router.forward()
      await vi.waitFor(() => expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/store', '/dashboard/service/pet']))
      expect(tabs.activeId.value).toBe(list)
    })

    it('shows the entry in the active tab when the tab of the list is closed', async () => {
      const { tabs, list, entry } = await twoTabsOnTheService()
      await tabs.close(list)

      await router.push({ path: '/dashboard/service/store', state: { dashboardTab: list } })

      expect(tabs.activeId.value).toBe(entry)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/store'])
    })
  })

  it('stays in the active tab when a selection is added to a page that two tabs show', async () => {
    const tabs = await useTabs()
    await router.push('/dashboard/service/pet')
    await tabs.openInNewTab('/dashboard/service/pet')
    const [first, second] = tabs.tabs.value.map(t => t.id)
    expect(tabs.activeId.value).toBe(second)

    await router.replace({ path: '/dashboard/service/pet', query: { request: 'a' } })

    expect(tabs.activeId.value).toBe(second)
    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/pet', '/dashboard/service/pet'])

    // the link of the first tab names it in the history state, which a selection keeps (the memory history of the test doesn't)
    tabs.activate(first)
    await router.push({ path: '/dashboard/service/pet', state: { dashboardTab: first } })
    await router.replace({ path: '/dashboard/service/pet', query: { request: 'a' }, state: { dashboardTab: first } })

    expect(tabs.activeId.value).toBe(first)
    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service/pet', '/dashboard/service/pet'])
  })

  it('activates the tab that shows the target for a link that names no tab', async () => {
    const tabs = await useTabs()
    await tabs.openInNewTab('/dashboard/service/pet')
    const [first, second] = tabs.tabs.value.map(t => t.id)
    expect(tabs.activeId.value).toBe(second)

    await router.push('/dashboard/service')

    expect(tabs.activeId.value).toBe(first)
    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/service/pet'])
  })

  it('opens a new tab for a path that is already open, with Ctrl and a middle click', async () => {
    const tabs = await useTabs()

    await tabs.openInNewTab('/dashboard/service')

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/service'])
    expect(tabs.activeId.value).toBe(tabs.tabs.value[1].id)
    expect(router.currentRoute.value.fullPath).toBe('/dashboard/service')
  })

  it('closes the active tab and shows the one next to it', async () => {
    const tabs = await useTabs()
    await tabs.openInNewTab('/dashboard/configs')

    await tabs.close(tabs.activeId.value!)

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service'])
    expect(router.currentRoute.value.path).toBe('/dashboard/service')
  })

  it('shows the tab on the right when the first tab is active and closed', async () => {
    const tabs = await useTabs()
    await tabs.openInNewTab('/dashboard/configs')
    const [first] = tabs.tabs.value.map(t => t.id)
    tabs.activate(first)
    await router.push('/dashboard/service')

    await tabs.close(first)

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/configs'])
    expect(tabs.activeId.value).toBe(tabs.tabs.value[0].id)
    expect(router.currentRoute.value.fullPath).toBe('/dashboard/configs')
  })

  it('restores tabs saved by the earlier version, without ids, and closes one of them', async () => {
    localStorage.setItem('dashboard-tabs', JSON.stringify({
      tabs: [
        { path: '/dashboard', lastActive: 1 },
        { path: '/dashboard/configs', lastActive: 3 },
        { path: '/dashboard/service/pet', lastActive: 2 },
      ],
      active: '/dashboard/configs',
    }))
    await router.push('/dashboard/configs')

    const tabs = await useTabs()

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard', '/dashboard/configs', '/dashboard/service/pet'])
    expect(tabs.activeId.value).toBe(tabs.tabs.value[1].id)
    expect(new Set(tabs.tabs.value.map(t => t.id)).size).toBe(3)

    await tabs.close(tabs.tabs.value[2].id)

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard', '/dashboard/configs'])
    expect(tabs.activeId.value).toBe(tabs.tabs.value[1].id)
  })

  it('leaves one active Overview and the address as they are when the only tab is closed', async () => {
    await router.push('/dashboard')
    const tabs = await useTabs()
    expect(paths(tabs.tabs.value)).toEqual(['/dashboard'])
    const navigations: string[] = []
    router.afterEach((to, _from, failure) => { if (!failure) navigations.push(to.fullPath) })

    await tabs.close(tabs.activeId.value!)

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard'])
    expect(tabs.activeId.value).toBe(tabs.tabs.value[0].id)
    expect(router.currentRoute.value.fullPath).toBe('/dashboard')
    expect(navigations).toEqual([])
  })

  describe('the start URL of the dashboard', () => {
    const saved = [
      { id: 1, path: '/dashboard', lastActive: 1 },
      { id: 2, path: '/dashboard/service', lastActive: 3 },
      { id: 3, path: '/dashboard/configs', lastActive: 2 },
    ]

    it.each([
      ['the tab that was active last time, also when it is not the Overview', 3, '/dashboard/configs'],
      ['the most recently active tab when the saved active tab matches no tab', 'missing', '/dashboard/service'],
    ])('shows %s and adds no tab', async (_name, active, shown) => {
      localStorage.setItem('dashboard-tabs', JSON.stringify({ tabs: saved, active }))
      await router.push('/dashboard')

      const tabs = await useTabs()

      await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(shown))
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard', '/dashboard/service', '/dashboard/configs'])
      expect(tabs.tabs.value.find(t => t.id === tabs.activeId.value)?.path).toBe(shown)
    })
  })

  it('describes a path by the title of its route', async () => {
    const tabs = await useTabs()

    expect(tabs.describe('/dashboard/configs')).toEqual({ label: 'Page', title: 'Page', method: undefined })
  })

  it('knows which links are dashboard pages', async () => {
    const tabs = await useTabs()
    const link = (href: string) => Object.assign(document.createElement('a'), { href })

    expect(tabs.dashboardPathOf(link('/dashboard/configs?refresh=5'))).toBe('/dashboard/configs?refresh=5')
    expect(tabs.dashboardPathOf(link('https://mokapi.io/docs'))).toBeUndefined()
    expect(tabs.dashboardPathOf(Object.assign(link('/dashboard/configs'), { target: '_blank' }))).toBeUndefined()
  })
  describe('openSearch', () => {
    const searchTabs = (tabs: Awaited<ReturnType<typeof useTabs>>) => tabs.tabs.value.filter(t => t.path.startsWith('/dashboard/search'))

    it('opens a new tab with an empty search', async () => {
      const tabs = await useTabs()

      await tabs.openSearch()

      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/search'])
      expect(tabs.activeId.value).toBe(tabs.tabs.value[1].id)
      expect(router.currentRoute.value.fullPath).toBe('/dashboard/search')
    })

    it('activates an open Search tab with its text, filters and selection', async () => {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/search?q=pet&group=recorded&selected=event%3Ahttp%3Ae1')
      const search = tabs.activeId.value
      await tabs.openInNewTab('/dashboard/configs')

      await tabs.openSearch()

      expect(tabs.activeId.value).toBe(search)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/search?q=pet&group=recorded&selected=event%3Ahttp%3Ae1', '/dashboard/configs'])
      expect(router.currentRoute.value.fullPath).toBe('/dashboard/search?q=pet&group=recorded&selected=event%3Ahttp%3Ae1')
    })

    it('changes nothing in the Search tab that is shown, but asks to focus the input again', async () => {
      const tabs = await useTabs()
      const address = '/dashboard/search?q=pet&selected=event%3Ahttp%3Ae1'
      await tabs.openInNewTab(address)
      const focused = tabs.searchFocus.value

      await tabs.openSearch()

      expect(searchTabs(tabs)).toHaveLength(1)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', address])
      expect(router.currentRoute.value.fullPath).toBe(address)
      expect(tabs.searchFocus.value).toBe(focused + 1)
    })

    it('asks to focus the input when it opens a tab and when it activates one', async () => {
      const tabs = await useTabs()
      expect(tabs.searchFocus.value).toBe(0)

      await tabs.openSearch()
      await tabs.openInNewTab('/dashboard/configs')
      await tabs.openSearch()

      expect(tabs.searchFocus.value).toBe(2)
    })

    it('takes the Search tab that was active last when there are two and another page is shown', async () => {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/search?q=a')
      const first = tabs.activeId.value
      await tabs.openInNewTab('/dashboard/search?q=b')
      const second = tabs.activeId.value
      await tabs.openInNewTab('/dashboard/configs')

      await tabs.openSearch()
      expect(tabs.activeId.value).toBe(second)

      tabs.activate(first!)
      await router.push('/dashboard/search?q=a')
      await router.push('/dashboard/configs')
      await tabs.openSearch()
      expect(tabs.activeId.value).toBe(first)
    })

    it('keeps the active Search tab when there are two', async () => {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/search?q=a')
      const first = tabs.activeId.value
      await tabs.openInNewTab('/dashboard/search?q=b')
      tabs.activate(first!)
      await router.push('/dashboard/search?q=a')

      await tabs.openSearch()

      expect(tabs.activeId.value).toBe(first)
      expect(searchTabs(tabs)).toHaveLength(2)
    })

    it('stays in its tab when the user searches for what another Search tab shows', async () => {
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/search?q=pet')
      const other = tabs.activeId.value
      await tabs.openInNewTab('/dashboard/search?q=order')
      const mine = tabs.activeId.value!

      await router.replace({ path: '/dashboard/search', query: { q: 'pet' }, state: { dashboardTab: mine } })

      expect(tabs.activeId.value).toBe(mine)
      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/search?q=pet', '/dashboard/search?q=pet'])
      expect(other).not.toBe(mine)
    })

    it('does not take a page of a service that is called search', async () => {
      router.addRoute({ path: '/dashboard/http/services/search', name: 'searchService', component: page, meta: live })
      const tabs = await useTabs()
      await tabs.openInNewTab('/dashboard/http/services/search')

      await tabs.openSearch()

      expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service', '/dashboard/http/services/search', '/dashboard/search'])
    })

    it('forgets what the tab showed when the tab is closed', async () => {
      const tabs = await useTabs()
      const { rememberSearch, recallSearch } = await import('./search-memory')
      await tabs.openSearch()
      const id = tabs.activeId.value!
      rememberSearch(id, { addressKey: 'pet', results: { facets: { group: [], protocol: [] }, groups: {} }, scrollTop: 10 })
      expect(recallSearch(id, 'pet')).toBeDefined()

      await tabs.close(id)

      expect(recallSearch(id, 'pet')).toBeUndefined()
    })
  })
})
