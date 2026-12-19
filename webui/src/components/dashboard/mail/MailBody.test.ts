import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import MailBody from './MailBody.vue'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: { value: { getAttachmentUrl: () => '' } } }),
}))

// Errors of event handlers and watchers end up in this handler instead of the console.
const errorHandler = vi.fn()

function mountMailBody() {
  return mount(MailBody, {
    props: { messageId: 'm1', body: 'Hello', contentType: 'text/plain' },
    global: { config: { errorHandler } },
  })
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
    const wrapper = mountMailBody()

    await wrapper.find('.bi-brightness-high-fill').trigger('click')

    expect(wrapper.find('#mail-body').attributes('data-theme')).toBe('light')
    expect(localStorage.getItem('mail-body-theme')).toBe('light')
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('switches the theme without reporting an error', async () => {
      const wrapper = mountMailBody()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      await wrapper.find('.bi-brightness-high-fill').trigger('click')
      await nextTick()

      expect(wrapper.find('#mail-body').attributes('data-theme')).toBe('light')
      expect(errorHandler).not.toHaveBeenCalled()
    })
  })
})
