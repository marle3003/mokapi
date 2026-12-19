import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { usePageSize } from './paging'

describe('usePageSize', () => {
  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('saves a changed page size', async () => {
    const size = usePageSize()

    size.value = 50
    await nextTick()

    expect(localStorage.getItem('page_size')).toBe('50')
  })

  describe('when saving fails', () => {
    // setItem throws when the storage is full (QuotaExceededError) or blocks writes but allows reads.
    it('does not report an error and keeps the page size in memory', async () => {
      const size = usePageSize()
      const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
      const consoleWarn = vi.spyOn(console, 'warn').mockImplementation(() => {})
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      size.value = 50
      await nextTick()

      expect(consoleError).not.toHaveBeenCalled()
      expect(consoleWarn).not.toHaveBeenCalled()
      expect(size.value).toBe(50)
    })
  })
})
