import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { refreshIntervalSeconds } from '@/composables/auto-refresh'
import { useDashboard } from '@/composables/dashboard'
import { useLogPause } from '@/composables/log-pause'
import type { EventQuery, EventsResult } from '@/types/dashboard'

// The events a log shows: `request` is what it asks the API for (query and page). They are reloaded
// while the log is shown, and the Pause stops the reload. A new request ends the pause, because it
// asks for other events. Nothing is asked while `request` is undefined. A log with more than one
// request hands the same `pause` to each of them.
export function useLiveEvents(request: () => EventQuery | undefined, pause = useLogPause()) {
    const { dashboard, getMode } = useDashboard()
    const route = useRoute()
    // The demo has no live events, so there is nothing to pause.
    const canPause = computed(() => getMode() === 'live' && refreshIntervalSeconds(route) !== undefined)
    const { paused, toggle: togglePause, resume } = pause
    const result = ref<ServiceEventPage | null>(null)
    const isLoading = ref(true)
    // false until the events have arrived once
    const hasData = ref(false)
    const error = ref<string | null>(null)
    let current: EventsResult | undefined

    watch(request, resume)
    watch(
        [() => dashboard.value, request, paused],
        ([db, query], _, onCleanup) => {
            // closing the previous fetch (onCleanup) stops its reload, the last result stays on the screen
            if (paused.value || !query) {
                return
            }
            const res = db.getEvents(query)

            current = res

            const stop = watch([res.data, res.isLoading, () => res.error?.value], ([v, loading, failure]) => {
                result.value = v
                isLoading.value = loading
                error.value = failure ?? null
                // set together with the data
                hasData.value = !!res.hasData?.value
            }, { immediate: true })

            onCleanup(() => {
                current = undefined
                stop()
                res.close()
            })
        },
        { immediate: true }
    )

    // Without a running request there is nothing to repeat, ending the pause sends one.
    function retry() {
        if (paused.value) {
            resume()
        } else {
            current?.refresh()
        }
    }

    return { result, isLoading, hasData, error, retry, paused, canPause, togglePause, resume }
}
