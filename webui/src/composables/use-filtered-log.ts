import { computed, ref, shallowRef, watch } from 'vue'
import { useEventLog, type LogQuery } from '@/composables/use-event-log'
import { useLiveEvents } from '@/composables/use-live-events'
import { useLogPause, type LogPause } from '@/composables/log-pause'

export type LogState = 'loading' | 'failed' | 'empty' | 'nothing-failed' | 'no-match' | 'list'

// What the log shows. `answer` describes the rows on screen and what was asked for to get them,
// `loadFailed` says that there is none because the request failed.
export function logState(loadFailed: boolean, answer?: { total: number, failedOnly: boolean, filtered: boolean }): LogState {
    if (loadFailed) {
        return 'failed'
    }
    if (!answer) {
        return 'loading'
    }
    if (answer.total > 0) {
        return 'list'
    }
    if (answer.filtered) {
        return 'no-match'
    }
    return answer.failedOnly ? 'nothing-failed' : 'empty'
}

// Why the log has nothing to show. A fetch that got no response rejects with a TypeError, whose text
// differs between browsers and tells a mock developer nothing. The message of an API error is kept.
export function loadFailureText(error: string): string {
    if (error.startsWith('TypeError:')) {
        return "Mokapi doesn't answer. Check that it's running, then try again."
    }
    return error.replace(/^Error: /, '')
}

// The events of a log that can be filtered: the page, its state, the number of failed events and
// Pause. `askedFor` is what the log asks for besides the page, `failed` in it is "Only failed".
export function useFilteredLog(askedFor: () => LogQuery, options: {
    // whether a filter besides "Only failed" narrows the log
    filtered: () => boolean
    // set by a log that offers "Only failed", which shows how many events failed
    countFailed?: boolean
    // the pause of a view that loads more than the log, e.g. the bars of a job: they stand still with it
    pause?: LogPause
}) {
    const pause = options.pause ?? useLogPause()
    const log = useEventLog(askedFor, pause)
    const { paging, query, isLoading, hasData, error, paused, canPause, togglePause } = log

    // only while nothing has arrived for the query, a failed reload keeps the rows
    const loadFailure = computed(() => hasData.value || !error.value ? null : loadFailureText(error.value))

    // The rows stay until the answer to a new filter or page is there, together with what was
    // asked for to get them, so that the state doesn't change before the rows do.
    const shown = shallowRef<{ result: ServiceEventPage, failedOnly: boolean, filtered: boolean }>()
    watch([log.result, hasData, isLoading, loadFailure], ([result, arrived, loading, failure]) => {
        if (failure) {
            shown.value = undefined
        } else if (result && (arrived || !loading)) {
            shown.value = { result, failedOnly: !!query.value.failed, filtered: options.filtered() }
        }
    }, { immediate: true })
    const result = computed(() => shown.value?.result ?? null)
    const events = computed(() => result.value?.items ?? [])
    const state = computed(() => logState(loadFailure.value !== null,
        shown.value && { ...shown.value, total: shown.value.result.total }))

    // While Only failed is on, the total of the log is the number. Otherwise one event is asked for,
    // whose total counts the failed events of the same place and filter.
    const count = useLiveEvents(() => options.countFailed && !query.value.failed
        ? { ...query.value, failed: true, page: 1, size: 1 }
        : undefined, pause)
    const failedCount = ref<number>()
    watch(shown, answer => {
        if (answer?.failedOnly) {
            failedCount.value = answer.result.total
        } else if (!answer && query.value.failed) {
            failedCount.value = undefined
        }
    }, { immediate: true })
    watch([count.result, count.hasData, count.error], ([counted, arrived, failure]) => {
        if (arrived) {
            failedCount.value = counted!.total
        } else if (failure) {
            failedCount.value = undefined
        }
    }, { immediate: true })

    function retry() {
        log.retry()
        count.retry()
    }

    return { paging, result, isLoading, events, paused, canPause, togglePause, state, loadFailure, retry, failedCount }
}
