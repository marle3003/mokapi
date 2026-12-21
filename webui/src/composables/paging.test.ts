import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

describe('useStreamEventsOrder', () => {
  const KEY = 'dashboard-stream-events-order'
  let useStreamEventsOrder: typeof import('./paging').useStreamEventsOrder

  // useLocalStorage shares the value per key and reads the storage once, so every test needs fresh modules
  beforeEach(async () => {
    vi.resetModules()
    ;({ useStreamEventsOrder } = await import('./paging'))
  })
  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('starts with the newest first', () => {
    expect(useStreamEventsOrder().value).toBe('newest')
  })

  it('reads a stored oldest', () => {
    localStorage.setItem(KEY, JSON.stringify('oldest'))

    expect(useStreamEventsOrder().value).toBe('oldest')
  })

  it('saves a changed order', async () => {
    const order = useStreamEventsOrder()

    order.value = 'oldest'
    await nextTick()

    expect(localStorage.getItem(KEY)).toBe('"oldest"')
  })

  it('reads a stored value that is not an order as newest, so the API never answers 400', () => {
    localStorage.setItem(KEY, JSON.stringify('sideways'))

    expect(useStreamEventsOrder().value).toBe('newest')
  })

  it('keeps the order in memory when saving fails', async () => {
    const order = useStreamEventsOrder()
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('full', 'QuotaExceededError')
    })

    order.value = 'oldest'
    await nextTick()

    expect(order.value).toBe('oldest')
  })
})
