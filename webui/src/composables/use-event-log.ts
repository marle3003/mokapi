import { computed, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { openedPage } from '@/composables/log-selection'
import { useLogRole } from '@/composables/log-role'
import { useLiveEvents } from '@/composables/use-live-events'
import { useLogPause } from '@/composables/log-pause'
import { usePageSize } from '@/composables/paging'
import type { HttpEventFilter } from '@/types/dashboard'
import type { EventOrder } from '../../lib/events'

export type LogQuery = { labels: Label[], http?: HttpEventFilter, order?: EventOrder, failed?: boolean }

// The recorded events of a log (requests, messages): the current page, reloaded while the log is
// shown, and the Pause that stops the reload (see `useLiveEvents`). `askedFor` is what the log asks for besides the page.
//
// The log that owns the selection in the frame of a service starts on the page that the click in the log of the entry
// passed in the history state (see `openedPage`). Otherwise the row would not be on the page.
export function useEventLog(askedFor: () => LogQuery, pause = useLogPause()) {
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
        current: useOpenedPage(),
        size: usePageSize(25),
    })

    const { result, isLoading, hasData, error, retry, paused, canPause, togglePause } = useLiveEvents(
        () => ({ page: paging.current, size: paging.size, ...query.value }), pause)
    const events = computed(() => result.value?.items ?? [])

    // Another query is another result, so it starts on page 1. 'sync' sets the page in the same tick as
    // the change: the request then sees query and page together and sends one request, not one
    // with the old page first.
    watch(query, () => { paging.current = 1 }, { flush: 'sync' })

    return { paging, query, result, isLoading, hasData, error, retry, events, paused, canPause, togglePause }
}

function useOpenedPage(): number {
    if (useLogRole() !== 'owner') {
        return 1
    }
    const route = useRoute()
    return openedPage(useRouter(), route.query, route.hash) ?? 1
}
