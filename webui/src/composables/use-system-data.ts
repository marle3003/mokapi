import { computed, ref, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { loadStateOf } from '@/composables/service'
import type { Dashboard, SystemResult } from '@/types/dashboard'

// One answer of the System view (the memory or the startup values), loaded while its tab is open and closed again when the user
// leaves it, so a tab asks for its own data and nothing else. `data` keeps the last answer after a failed reload (see `keptResult`),
// `loadedAt` is the time it arrived. `retry` is Refresh and Try again.
export function useSystemData<T>(open: MaybeRefOrGetter<boolean>, load: (dashboard: Dashboard) => SystemResult<T>) {
  const { dashboard } = useDashboard()
  const result = shallowRef<SystemResult<T>>()
  const loadedAt = ref<Date>()

  watch(() => toValue(open), (isOpen, _, onCleanup) => {
    if (!isOpen) {
      result.value = undefined
      loadedAt.value = undefined
      return
    }
    const response = load(dashboard.value)
    result.value = response
    onCleanup(() => response.close())
  }, { immediate: true })

  const data = computed(() => result.value?.data.value ?? null)
  watch(data, answer => {
    if (answer) {
      loadedAt.value = new Date()
    }
  }, { immediate: true })

  const loadState = computed(() => loadStateOf({ error: result.value?.error.value }, data.value !== null))
  const retry = () => result.value?.retry()

  return { data, loadState, loadedAt, retry }
}
