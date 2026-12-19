import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import Header from './Header.vue'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: { value: { getAppInfo: () => ({ data: undefined, isLoading: true, close: () => {} }) } },
    getMode: () => 'live',
  }),
}))

// Errors of event handlers and watchers end up in this handler instead of the console.
const errorHandler = vi.fn()

function mountHeader() {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }] })
  // The theme is applied when the page loads, so switching it reloads the page.
  const reload = vi.spyOn(router, 'go').mockImplementation(() => {})
  const wrapper = mount(Header, {
    global: { plugins: [router], provide: { nav: {} }, config: { errorHandler }, stubs: { LayoutSwitch: true, RouterLink: true } },
  })
  return { wrapper, reload }
}

describe('Header', () => {
  beforeEach(() => {
    errorHandler.mockReset()
    document.documentElement.setAttribute('data-theme', 'dark')
    // The search dialog belongs to another component, the header attaches its listeners to it.
    document.body.innerHTML = '<div id="search-docs"></div>'
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('saves the other theme and reloads the page', async () => {
    const { wrapper, reload } = mountHeader()

    await wrapper.find('button[aria-label^="Switch"]').trigger('click')

    expect(localStorage.getItem('theme')).toBe('light')
    expect(reload).toHaveBeenCalledWith(0)
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('reloads the page without reporting an error', async () => {
      const { wrapper, reload } = mountHeader()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      await wrapper.find('button[aria-label^="Switch"]').trigger('click')

      expect(errorHandler).not.toHaveBeenCalled()
      expect(reload).toHaveBeenCalledWith(0)
    })
  })
})
