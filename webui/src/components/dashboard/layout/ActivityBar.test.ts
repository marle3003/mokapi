import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, reactive } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'

const { openSearch, route, mode } = vi.hoisted(() => ({ openSearch: vi.fn(), route: { name: 'dashboard' } as { name: string }, mode: { demo: false } }))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ openSearch }) }))
vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ({ value: mode.demo ? name + '-demo' : name }) }))
vi.mock('@/composables/dashboard-sections', () => ({
  useSectionVisibility: (appInfo: () => { search: { enabled: boolean } }) =>
    computed(() => ({ faker: true, playground: true, search: appInfo().search.enabled })),
}))
vi.mock('vue-router', () => ({ useRoute: () => reactiveRoute }))
const reactiveRoute = reactive(route)

let wrapper: VueWrapper

// the layout state (sidebar, overlay) is at module level, so every test mounts with fresh modules
async function mountBar(options: { search?: boolean, narrow?: boolean } = {}) {
  vi.stubGlobal('matchMedia', () => ({ matches: options.narrow ?? false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  vi.resetModules()
  const { default: ActivityBar } = await import('./ActivityBar.vue')
  const { useDashboardLayout } = await import('@/composables/dashboard-layout')
  wrapper = mount(ActivityBar, {
    props: { appInfo: { search: { enabled: options.search ?? true } } as never },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } },
  })
  return { layout: useDashboardLayout(), services: wrapper.get('[aria-label="Services"]'), search: wrapper.find('[aria-label="Search"]') }
}

describe('ActivityBar', () => {
  beforeEach(() => {
    localStorage.clear()
    openSearch.mockReset()
    reactiveRoute.name = 'dashboard'
    mode.demo = false
  })

  afterEach(() => {
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  describe('the Search icon', () => {
    it('opens the Search tab', async () => {
      const { search } = await mountBar()

      await search.trigger('click')

      expect(openSearch).toHaveBeenCalledOnce()
    })

    it('is not there when the search is not enabled', async () => {
      const { search } = await mountBar({ search: false })

      expect(search.exists()).toBe(false)
    })

    it('leaves the sidebar as it is, whether it is open or collapsed', async () => {
      const { search, layout } = await mountBar()
      await search.trigger('click')
      expect(layout.isSidebarOpen(false)).toBe(true)

      layout.toggleSidebar(false)
      await search.trigger('click')

      expect(layout.isSidebarOpen(false)).toBe(false)
    })

    it('is the current page while the search is shown', async () => {
      const { search } = await mountBar()
      expect(search.attributes('aria-current')).toBeUndefined()
      expect(search.classes()).not.toContain('active')

      reactiveRoute.name = 'search'
      await wrapper.vm.$nextTick()

      expect(search.attributes('aria-current')).toBe('page')
      expect(search.classes()).toContain('active')
    })
  })

  describe('the Playground icon', () => {
    const playground = () => wrapper.get('[aria-label="Playground"]')

    it.each([['live', 'playground', false], ['live', 'playgroundScript', false], ['demo', 'playground-demo', true], ['demo', 'playgroundScript-demo', true]])(
      'is the current page in the %s dashboard on the route %s', async (_mode, name, demo) => {
        mode.demo = demo
        await mountBar()
        expect(playground().classes()).not.toContain('active')

        reactiveRoute.name = name
        await wrapper.vm.$nextTick()

        expect(playground().attributes('aria-current')).toBe('page')
        expect(playground().classes()).toContain('active')
      })

    it('is not the current page on another route', async () => {
      await mountBar()
      reactiveRoute.name = 'configs'
      await wrapper.vm.$nextTick()

      expect(playground().attributes('aria-current')).toBeUndefined()
      expect(playground().classes()).not.toContain('active')
    })
  })

  describe('the System icon', () => {
    const system = () => wrapper.get('[aria-label="System"]')

    it('is the last icon and sits apart from the views above it', async () => {
      await mountBar()

      const icons = wrapper.findAll('.activity-bar-item')

      expect(icons[icons.length - 1].element).toBe(system().element)
      expect(system().classes()).toContain('activity-bar-bottom')
      expect(icons.filter(icon => icon.classes().includes('activity-bar-bottom'))).toHaveLength(1)
    })

    it.each([
      ['live', 'system', false], ['live', 'systemStartup', false], ['live', 'systemStores', false],
      ['demo', 'system-demo', true], ['demo', 'systemStartup-demo', true], ['demo', 'systemStores-demo', true],
    ])('is the current page in the %s dashboard on the route %s', async (_mode, name, demo) => {
      mode.demo = demo
      await mountBar()
      expect(system().classes()).not.toContain('active')

      reactiveRoute.name = name
      await wrapper.vm.$nextTick()

      expect(system().attributes('aria-current')).toBe('page')
      expect(system().classes()).toContain('active')
    })

    it('is not the current page on another route', async () => {
      await mountBar()
      reactiveRoute.name = 'jobs'
      await wrapper.vm.$nextTick()

      expect(system().attributes('aria-current')).toBeUndefined()
      expect(system().classes()).not.toContain('active')
    })
  })

  describe('the Services icon', () => {
    it('is pressed while the sidebar is open and collapses and expands it', async () => {
      const { services, layout } = await mountBar()
      expect(services.attributes('aria-pressed')).toBe('true')

      await services.trigger('click')

      expect(layout.isSidebarOpen(false)).toBe(false)
      expect(services.attributes('aria-pressed')).toBe('false')

      await services.trigger('click')

      expect(layout.isSidebarOpen(false)).toBe(true)
      expect(services.attributes('aria-pressed')).toBe('true')
    })

    it('is not pressed when an older version stored a collapsed sidebar', async () => {
      localStorage.setItem('dashboard-sidebar-collapsed', 'true')

      const { services } = await mountBar()

      expect(services.attributes('aria-pressed')).toBe('false')
    })

    it('opens the overlay in a narrow window', async () => {
      const { services, layout } = await mountBar({ narrow: true })

      await services.trigger('click')

      expect(layout.isSidebarOpen(true)).toBe(true)
      expect(localStorage.getItem('dashboard-sidebar-collapsed')).toBeNull()
    })
  })
})
