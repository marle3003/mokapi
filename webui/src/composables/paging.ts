import { computed, ref, watch } from 'vue'
import { saveToStorage, useLocalStorage } from '@/composables/local-storage'
import type { EventOrder } from '../../lib/events'

export function usePageSize(defaultSize = 25) {
  const STORAGE_KEY = 'page_size'

  // Read initial value from local storage, or fall back to default
  const savedSize = localStorage.getItem(STORAGE_KEY)
  const pageSize = ref(savedSize ? parseInt(savedSize, 10) : defaultSize)

  // Watch for changes and save them automatically to local storage
  watch(pageSize, (newSize) => {
    saveToStorage(STORAGE_KEY, newSize.toString())
  })

  return pageSize
}

// Only the Events view of a stream reads in this order, other logs keep newest first.
// A stored value that isn't an order (edited by hand) reads as newest, so the API never answers 400.
export function useStreamEventsOrder() {
  const stored = useLocalStorage<EventOrder>('dashboard-stream-events-order', 'newest', { sync: false })
  return computed<EventOrder>({
    get: () => stored.value === 'oldest' ? 'oldest' : 'newest',
    set: order => { stored.value = order },
  })
}
