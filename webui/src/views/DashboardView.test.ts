import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'

// The shell of the dashboard around the layout. Only the shortcut `/` is tested here: it opens the Search tab
// when the search is enabled, and the layout (with its tabs) exists once the app info has arrived.
const { openSearch, appInfo } = vi.hoisted(() => ({
  openSearch: vi.fn(() => Promise.resolve()),
  appInfo: { current: undefined as unknown },
}))

vi.mock('vue-router', () => ({ useRoute: () => ({ meta: { mode: 'live' }, name: 'dashboard', fullPath: '/dashboard' }) }))
vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: ref({ getAppInfo: () => appInfo.current }),
    setMode: vi.fn(),
    getMode: () => 'live',
  }),
  getRouteName: (name: string) => ref(name),
}))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ openSearch }) }))
vi.mock('@/composables/refresh-manager', () => ({
  useRefreshManager: () => ({ progress: ref(0), start: vi.fn(), isActive: ref(false), pause: vi.fn(), resume: vi.fn() }),
}))
vi.mock('@/composables/connection', () => ({
  useConnection: () => ({ isConnected: ref(true), start: vi.fn(), stop: vi.fn() }),
}))
vi.mock('@/composables/github-star-hint', () => ({ useGithubStarHint: () => ({ record: vi.fn() }) }))
vi.mock('@/composables/meta', () => ({ useMeta: vi.fn() }))
vi.mock('@/composables/route-title', () => ({ routeTitle: () => 'Dashboard' }))
// the real layout imports the router and with it every view
vi.mock('@/components/dashboard/layout/TabbedLayout.vue', () => ({ default: { template: '<div data-stub="layout" />' } }))

let wrapper: VueWrapper

async function mountDashboard(searchEnabled: boolean) {
  appInfo.current = { data: { search: { enabled: searchEnabled } }, isLoading: false, close: vi.fn() }
  const { default: DashboardView } = await import('./DashboardView.vue')
  const stub = (name: string) => ({ template: `<div data-stub="${name}" />` })
  wrapper = mount(DashboardView, { global: { stubs: { ConnectionLostBanner: stub('banner'), GithubStarToast: stub('toast') } } })
}

function pressSlash() {
  const event = new KeyboardEvent('keydown', { key: '/', cancelable: true })
  window.dispatchEvent(event)
  return event
}

describe('DashboardView: the shortcut /', () => {
  beforeEach(() => {
    vi.resetModules()
    openSearch.mockClear()
  })

  afterEach(() => wrapper.unmount())

  it('opens the Search tab when the search is enabled', async () => {
    await mountDashboard(true)

    const event = pressSlash()

    expect(openSearch).toHaveBeenCalledTimes(1)
    expect(event.defaultPrevented).toBe(true)
  })

  it('does nothing when the search is not enabled, so the key stays what it is', async () => {
    await mountDashboard(false)

    const event = pressSlash()

    expect(openSearch).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })
})
