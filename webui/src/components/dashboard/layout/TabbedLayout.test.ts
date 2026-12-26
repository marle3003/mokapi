import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useDashboardLayout } from '@/composables/dashboard-layout'
import TabbedLayout from './TabbedLayout.vue'

const { searchFocus } = vi.hoisted(() => ({ searchFocus: { current: undefined as unknown as { value: number } } }))
vi.mock('@/composables/use-tabs', async () => {
  const { ref } = await import('vue')
  searchFocus.current = ref(0)
  return { useTabs: () => ({ openInNewTab: vi.fn(), dashboardPathOf: vi.fn(), searchFocus: searchFocus.current }) }
})
vi.mock('@/composables/dashboard-tabs', () => ({ viewKey: () => 'view' }))
vi.mock('@/composables/covering-width', () => ({ useCoveringWidth: () => ref(false) }))

let wrapper: VueWrapper
const layout = useDashboardLayout()

function mountLayout(narrow: boolean) {
  vi.stubGlobal('matchMedia', () => ({ matches: narrow, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  const stub = (name: string) => ({ template: `<div data-stub="${name}" />` })
  wrapper = mount(TabbedLayout, {
    props: { appInfo: {} as never },
    global: {
      mocks: { $route: {} },
      stubs: { ActivityBar: stub('activity-bar'), Sidebar: stub('sidebar'), TabBar: stub('tab-bar'), DashboardViews: stub('views') },
    },
  })
}

const sidebar = () => wrapper.find('[data-stub="sidebar"]')

// The Search icon and `/` count up `searchFocus` to ask the search for the focus
describe('TabbedLayout: opening the search', () => {
  beforeEach(() => localStorage.clear())

  afterEach(() => {
    wrapper.unmount()
    layout.closeOverlay()
    vi.unstubAllGlobals()
  })

  it('closes the overlay of the sidebar in a narrow window, which would cover the search', async () => {
    mountLayout(true)
    layout.toggleSidebar(true)
    await nextTick()
    expect(sidebar().exists()).toBe(true)

    searchFocus.current.value++
    await nextTick()

    expect(layout.isSidebarOpen(true)).toBe(false)
    expect(sidebar().exists()).toBe(false)
  })

  it('leaves the sidebar of a wide window as it is', async () => {
    mountLayout(false)
    expect(sidebar().exists()).toBe(true)

    searchFocus.current.value++
    await nextTick()

    expect(sidebar().exists()).toBe(true)
  })
})
