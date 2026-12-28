import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import type { ServiceTab } from '@/composables/service-tabs'
import ServiceTabs from './ServiceTabs.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

const mounted: VueWrapper[] = []

async function mountTabs(tabs: ServiceTab[], location = '/service', props: Record<string, unknown> = {}) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: viewlessRoutes([{ path: '/service', name: 'service' }, { path: '/other', name: 'other' }]),
  })
  await router.push(location)
  // attached, so that the focus moves
  const wrapper = mount(ServiceTabs, {
    props: { tabs, selectionKey: 'request', ...props },
    slots: { paths: '<p>the paths</p>', servers: '<p>the servers</p>', other: '<p>another view</p>' },
    global: { plugins: [router] },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router, tabs: () => wrapper.findAll('[role="tab"]') }
}

const serviceTabs: ServiceTab[] = [{ id: 'paths', label: 'Paths', count: 12 }, { id: 'servers', label: 'Servers' }]

afterEach(() => mounted.splice(0).forEach(w => w.unmount()))

const focus = (element: Element) => (element as HTMLElement).focus()

describe('ServiceTabs', () => {
  describe('the tabs of a service, which live in the hash', () => {
    it('shows the tabs with the count of the first one, and the content of the selected tab only', async () => {
      const { wrapper, tabs } = await mountTabs(serviceTabs)

      expect(tabs().map(tab => tab.text())).toEqual(['Paths 12', 'Servers'])
      expect(tabs()[0].attributes('aria-selected')).toBe('true')
      expect(wrapper.get('[role="tabpanel"]').text()).toBe('the paths')
    })

    it('selects a tab by replacing the hash, and tells which one it was', async () => {
      const { wrapper, router, tabs } = await mountTabs(serviceTabs)

      await tabs()[1].trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.hash).toBe('#tab-servers')
      expect(wrapper.get('[role="tabpanel"]').text()).toBe('the servers')
      expect(wrapper.emitted('select')).toEqual([['servers']])
    })

    it('moves the selection and the focus with the arrow keys', async () => {
      const { router, tabs } = await mountTabs(serviceTabs)
      focus(tabs()[0].element)

      await tabs()[0].trigger('keydown', { key: 'ArrowRight' })
      await flushPromises()

      expect(router.currentRoute.value.hash).toBe('#tab-servers')
      expect(document.activeElement).toBe(tabs()[1].element)
    })

    it('has one stop for the Tab key, the selected tab', async () => {
      const { tabs } = await mountTabs(serviceTabs, '/service#tab-servers')

      expect(tabs().map(tab => tab.attributes('tabindex'))).toEqual(['-1', '0'])
    })

    it('names the region', async () => {
      const { wrapper } = await mountTabs(serviceTabs, '/service', { label: 'Topic Data' })

      expect(wrapper.get('section').attributes('aria-label')).toBe('Topic Data')
    })
  })

  describe('tabs with an address of their own', () => {
    const addressed: ServiceTab[] = [
      { id: 'paths', label: 'Paths', to: { name: 'service' } },
      { id: 'other', label: 'Other', to: { name: 'other' } },
    ]

    it('leads to the address of the tab and leaves the hash alone', async () => {
      const { router, tabs } = await mountTabs(addressed, '/service', { selectionKey: undefined, active: 'paths' })

      await tabs()[1].trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/other')
    })

    it('shows the tab that the view says is open, and its content', async () => {
      const { wrapper, tabs } = await mountTabs(addressed, '/other', { selectionKey: undefined, active: 'other' })

      expect(tabs().map(tab => tab.attributes('aria-selected'))).toEqual(['false', 'true'])
      expect(wrapper.get('[role="tabpanel"]').text()).toBe('another view')
    })

    it('leads to the address with the arrow keys, and the focus stays on the tab', async () => {
      const { router, tabs } = await mountTabs(addressed, '/service', { selectionKey: undefined, active: 'paths' })
      focus(tabs()[0].element)

      await tabs()[0].trigger('keydown', { key: 'ArrowRight' })
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/other')
      expect(document.activeElement).toBe(tabs()[1].element)
    })
  })
})
