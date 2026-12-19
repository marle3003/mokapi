import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import ReleaseNotes from './ReleaseNotes.vue'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: ref({ getAppInfo: () => ({ data: undefined, isLoading: true, close: () => {} }) }),
  }),
}))
vi.mock('@/composables/release-notes', () => ({ useReleaseNotes: () => ref('') }))
vi.mock('@/router', () => ({ useRoute: () => ({ query: {} }) }))

// Errors of event handlers and watchers end up in this handler instead of the console.
const errorHandler = vi.fn()

function mountReleaseNotes() {
  return mount(ReleaseNotes, { global: { config: { errorHandler } } })
}

function buttonLabelled(wrapper: ReturnType<typeof mountReleaseNotes>, text: string) {
  return wrapper.findAll('button').find(b => b.text() === text)!
}

describe('ReleaseNotes', () => {
  beforeEach(() => {
    errorHandler.mockReset()
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('hides the release notes for 12 hours when they are closed', async () => {
    const wrapper = mountReleaseNotes()

    await buttonLabelled(wrapper, 'Close').trigger('click')

    expect(localStorage.getItem('release-notes-hide')).not.toBeNull()
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('closes without reporting an error', async () => {
      const wrapper = mountReleaseNotes()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      await buttonLabelled(wrapper, 'Close').trigger('click')

      expect(errorHandler).not.toHaveBeenCalled()
    })
  })
})
