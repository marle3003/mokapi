import { ref, watch } from 'vue'
import { saveToStorage } from '@/composables/local-storage'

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
