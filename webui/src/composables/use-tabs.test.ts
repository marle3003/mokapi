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
  })

  it('closes the active tab and shows the one next to it', async () => {
    const tabs = await useTabs()
    await tabs.openInNewTab('/dashboard/configs')

    await tabs.close(tabs.activeId.value!)

    expect(paths(tabs.tabs.value)).toEqual(['/dashboard/service'])
    expect(router.currentRoute.value.path).toBe('/dashboard/service')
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
})
