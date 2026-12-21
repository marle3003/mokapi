import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { refreshIntervalSeconds } from '@/composables/auto-refresh'
import { useDashboard } from '@/composables/dashboard'
import { useLogPause } from '@/composables/log-pause'
import { usePageSize } from '@/composables/paging'
import type { HttpEventFilter } from '@/types/dashboard'
import type { EventOrder } from '../../lib/events'

type LogQuery = { labels: Label[], http?: HttpEventFilter, order?: EventOrder }

// The recorded events of a log (requests, messages): the current page, reloaded while the log is
// shown, and the Pause that stops the reload. `query` is what the log asks for besides the page.
export function useEventLog(askedFor: () => LogQuery) {
    // Compared by content: a log that is built from reloaded data (the service of its view) rebuilds
    // an equal query on every reload, which must neither end the pause nor restart the request. The
    // text of the last query is kept, because the query itself may share objects that are edited in place.
    let lastText = ''
    let last: LogQuery | undefined
    const query = computed<LogQuery>(() => {
        const next = askedFor()
        const text = JSON.stringify(next)
        if (!last || text !== lastText) {
            last = next
            lastText = text
        }
        return last
    })
    const paging = reactive({
        current: 1,
        size: usePageSize(25),
    })

    const { dashboard, getMode } = useDashboard()
    const route = useRoute()
    // The demo has no live events, so there is nothing to pause.
    const canPause = computed(() => getMode() === 'live' && refreshIntervalSeconds(route) !== undefined)
    const { paused, toggle: togglePause, resume } = useLogPause()
    const result = ref<ServiceEventPage | null>(null)
    const isLoading = ref(true)
    const events = computed(() => result.value?.items ?? [])

    // Another query is another result, so it starts on page 1. 'sync' sets the page in the same tick as
    // the change: the request below then sees query and page together and sends one request, not one
    // with the old page first.
    watch(query, () => { paging.current = 1 }, { flush: 'sync' })
    // A new query or page asks for other events, which ends the pause.
    watch([() => paging.current, () => paging.size, query], resume)
    watch(
        [() => dashboard.value, () => paging.current, () => paging.size, query, paused],
        ([db], _, onCleanup) => {
            // closing the previous fetch (onCleanup) stops its reload, the last result stays on the screen
            if (paused.value) {
                return
            }
            const res = db.getEvents({ page: paging.current, size: paging.size, ...query.value })

            const stop = watch([res.data, res.isLoading], ([v, loading]) => { result.value = v; isLoading.value = loading }, { immediate: true })

            onCleanup(() => {
                stop()
                res.close()
            })
        },
        { immediate: true }
    )

    return { paging, result, isLoading, events, paused, canPause, togglePause }
}
