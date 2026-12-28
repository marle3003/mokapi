import { computed, onUnmounted } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { useMetrics } from '@/composables/metrics'
import { useNow } from '@/composables/use-now'
import { usePrettyDates } from '@/composables/usePrettyDate'

// How long Mokapi has been running, from the metrics of the application like the heading of the overview. Missing until they arrive.
export function useSystemUptime() {
  const metrics = useDashboard().dashboard.value.getMetrics('app')
  onUnmounted(metrics.close)
  const { sum } = useMetrics()
  const { fromNow, format } = usePrettyDates()
  // the length of time is written again while the page is open
  const now = useNow(60_000)

  return computed(() => {
    const start = sum(metrics.data ?? [], 'app_start_timestamp')
    return start && now.value ? { text: fromNow(start, true), since: format(start) } : undefined
  })
}
