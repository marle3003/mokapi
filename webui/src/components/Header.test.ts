import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: { value: { getAppInfo: () => ({ data: undefined, isLoading: true, close: () => {} }) } },
    getMode: () => 'live',
  }),
}))

// Errors of event handlers and watchers end up in this handler instead of the console.
const errorHandler = vi.fn()

// The theme is shared state of the composable, so each test loads the header with a fresh one. The
// router comes from the same module graph, otherwise the header doesn't find it.
async function loadHeader() {
  vi.resetModules()
  const { createMemoryHistory, createRouter } = await import('vue-router')
  const Header = (await import('./Header.vue')).default
  // the header links to named routes (dashboard) and to paths
  const view = { template: '<div/>' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: view },
      { path: '/dashboard', name: 'dashboard', component: view },
      { path: '/dashboard-demo', name: 'dashboard-demo', component: view },
      { path: '/:rest(.*)*', component: view },
    ],
  })
  // The theme is applied without a reload, the page must not navigate.
  const reload = vi.spyOn(router, 'go').mockImplementation(() => {})
  return { Header, router, reload }
}

async function mountHeader() {
  const { Header, router, reload } = await loadHeader()
  const wrapper = mount(Header, {
    global: { plugins: [router], provide: { nav: {} }, config: { errorHandler }, stubs: { LayoutSwitch: true, RouterLink: true } },
  })
  return { wrapper, reload }
}

const themeButton = (wrapper: VueWrapper) => wrapper.find('button[aria-label^="Switch"]')

describe('Header', () => {
  beforeEach(() => {
    errorHandler.mockReset()
    document.documentElement.setAttribute('data-theme', 'dark')
    document.documentElement.removeAttribute('data-bs-theme')
    document.documentElement.removeAttribute('style')
    // The search dialog belongs to another component, the header attaches its listeners to it.
    document.body.innerHTML = '<div id="search-docs"></div>'
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  describe('theme button', () => {
    it('switches the theme without reloading the page', async () => {
      const { wrapper, reload } = await mountHeader()

      await themeButton(wrapper).trigger('click')

      const html = document.documentElement
      expect(html.getAttribute('data-theme')).toBe('light')
      expect(html.getAttribute('data-bs-theme')).toBe('light')
      expect(html.getAttribute('style')).toBe('color-scheme:light')
      expect(reload).not.toHaveBeenCalled()
    })

    it('saves the theme for the next visit', async () => {
      const { wrapper } = await mountHeader()

      await themeButton(wrapper).trigger('click')

      expect(localStorage.getItem('theme')).toBe('light')
    })

    it('names the theme it switches to', async () => {
      const { wrapper } = await mountHeader()
      expect(themeButton(wrapper).attributes('title')).toBe('Switch to light mode')

      await themeButton(wrapper).trigger('click')

      expect(themeButton(wrapper).attributes('title')).toBe('Switch to dark mode')
      expect(themeButton(wrapper).attributes('aria-label')).toBe('Switch to dark mode')
    })

    // The prerendered page is the same for every visitor, so it can't name the theme.
    it('has a neutral name in the prerendered page', async () => {
      const { Header, router } = await loadHeader()
      await router.push('/')

      const app = createSSRApp(Header).use(router).provide('nav', {})
      app.component('LayoutSwitch', () => null)

      const html = await renderToString(app)

      expect(html).toContain('title="Switch theme"')
      expect(html).toContain('aria-label="Switch theme"')
    })
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('still switches the theme without reporting an error', async () => {
      const { wrapper } = await mountHeader()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      await themeButton(wrapper).trigger('click')

      expect(document.documentElement.getAttribute('data-theme')).toBe('light')
      expect(errorHandler).not.toHaveBeenCalled()
    })
  })
})
