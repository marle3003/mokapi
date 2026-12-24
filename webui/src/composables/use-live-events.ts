import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { refreshIntervalSeconds } from '@/composables/auto-refresh'
import { useDashboard } from '@/composables/dashboard'
import { useLogPause } from '@/composables/log-pause'
import type { EventQuery } from '@/types/dashboard'

// The events a log shows: `request` is what it asks the API for (query and page). They are reloaded
// while the log is shown, and the Pause stops the reload. A new request ends the pause, because it
// asks for other events.
export function useLiveEvents(request: () => EventQuery) {
    const { dashboard, getMode } = useDashboard()
    const route = useRoute()
    // The demo has no live events, so there is nothing to pause.
    const canPause = computed(() => getMode() === 'live' && refreshIntervalSeconds(route) !== undefined)
    const { paused, toggle: togglePause, resume } = useLogPause()
    const result = ref<ServiceEventPage | null>(null)
    const isLoading = ref(true)
    // false until the events have arrived once
    const hasData = ref(false)

    watch(request, resume)
    watch(
        [() => dashboard.value, request, paused],
        ([db, query], _, onCleanup) => {
            // closing the previous fetch (onCleanup) stops its reload, the last result stays on the screen
            if (paused.value) {
                return
            }
            const res = db.getEvents(query)

            const stop = watch([res.data, res.isLoading], ([v, loading]) => {
                result.value = v
                isLoading.value = loading
                // set together with the data
                hasData.value = !!res.hasData?.value
            }, { immediate: true })

            onCleanup(() => {
                stop()
                res.close()
            })
        },
        { immediate: true }
    )

    return { result, isLoading, hasData, paused, canPause, togglePause, resume }
}
