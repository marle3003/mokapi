import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: { value: { getAttachmentUrl: () => '' } } }),
}))

// Errors of event handlers and watchers end up in this handler instead of the console.
const errorHandler = vi.fn()

// The dashboard theme is shared state of the composable, so each test gets a fresh one. The body is
// mounted after the reset, so both share the module.
async function mountMailBody() {
  vi.resetModules()
  const MailBody = (await import('./MailBody.vue')).default
  const { useTheme } = await import('@/composables/theme')
  const wrapper = mount(MailBody, {
    props: { messageId: 'm1', body: 'Hello', contentType: 'text/plain' },
    global: { config: { errorHandler } },
  })
  const bodyTheme = () => wrapper.find('#mail-body').attributes('data-theme')
  const switchDashboardTheme = async () => {
    useTheme().toggleTheme()
    await nextTick()
  }
  return { wrapper, bodyTheme, switchDashboardTheme }
}

describe('MailBody', () => {
  beforeEach(() => {
    errorHandler.mockReset()
    document.documentElement.setAttribute('data-theme', 'dark')
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('switches to the light theme and remembers it', async () => {
    const { wrapper, bodyTheme } = await mountMailBody()

    await wrapper.find('.bi-brightness-high-fill').trigger('click')

    expect(bodyTheme()).toBe('light')
    expect(localStorage.getItem('mail-body-theme')).toBe('light')
  })

  describe('follows the dashboard theme', () => {
    it('changes with the dashboard', async () => {
      const { bodyTheme, switchDashboardTheme } = await mountMailBody()
      expect(bodyTheme()).toBe('dark')

      await switchDashboardTheme()
      expect(bodyTheme()).toBe('light')

      await switchDashboardTheme()
      expect(bodyTheme()).toBe('dark')
    })

    it('stays light in the dark dashboard when light is stored', async () => {
      localStorage.setItem('mail-body-theme', 'light')

      const { bodyTheme, switchDashboardTheme } = await mountMailBody()
      expect(bodyTheme()).toBe('light')

      await switchDashboardTheme()
      await switchDashboardTheme()
      expect(bodyTheme()).toBe('light')
    })

    it('stays dark after a manual switch in the light dashboard', async () => {
      document.documentElement.setAttribute('data-theme', 'light')
      const { wrapper, bodyTheme, switchDashboardTheme } = await mountMailBody()
      expect(bodyTheme()).toBe('light')

      await wrapper.find('.bi-moon-fill').trigger('click')
      expect(bodyTheme()).toBe('dark')

      await switchDashboardTheme()
      expect(bodyTheme()).toBe('dark')
    })

    it('stays light after a manual switch in the dark dashboard', async () => {
      const { wrapper, bodyTheme, switchDashboardTheme } = await mountMailBody()

      await wrapper.find('.bi-brightness-high-fill').trigger('click')
      await switchDashboardTheme()

      expect(bodyTheme()).toBe('light')
    })
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('switches the theme without reporting an error', async () => {
      const { wrapper, bodyTheme } = await mountMailBody()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      await wrapper.find('.bi-brightness-high-fill').trigger('click')
      await nextTick()

      expect(bodyTheme()).toBe('light')
      expect(errorHandler).not.toHaveBeenCalled()
    })
  })
})
