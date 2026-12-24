import { computed, reactive, ref, shallowRef, watch, type Ref } from 'vue'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useEventLog } from '@/composables/use-event-log'
import { useServiceList } from '@/composables/use-service-list'
import { useLiveEvents } from '@/composables/use-live-events'
import { useLogPause } from '@/composables/log-pause'
import {
    defaultFilter, filterChips, loadFilter, saveFilter, toEventQuery,
    type FilterField, type HttpRequestFilter,
} from '@/composables/http-request-filter'
import type { HttpEventFilter } from '@/types/dashboard'

// What an HTTP request log is told by the place it is shown in: all APIs, one API, or one operation.
export interface HttpRequestLogProps {
    serviceName?: string
    path?: string
    method?: string
}

// What differs between the logs built on top of it: the key of the saved filter and the part of
// the query that the log fixes (e.g. no webhook calls).
export interface HttpRequestLogOptions {
    storageKey: string
    http: HttpEventFilter
    // set by a log that offers "Only failed", which shows how many requests failed
    countFailed?: boolean
}

export type HttpRequestLogState = 'loading' | 'failed' | 'empty' | 'nothing-failed' | 'no-match' | 'list'

// A sub tab of the detail panel
export type RequestTab = 'Response' | 'Request' | 'Headers' | 'Trace'

// What the log shows. `answer` describes the rows on screen and what was asked for to get them,
// `loadFailed` says that there is none because the request failed.
export function httpRequestLogState(loadFailed: boolean, answer?: { total: number, failedOnly: boolean, filtered: boolean }): HttpRequestLogState {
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

// The labels of every HTTP request. The type keeps the messages of a stream, which are events of
// the same namespace, out of the log.
export function httpRequestLabels(): Label[] {
    return [{ name: 'namespace', value: 'http' }, { name: 'type', value: 'request' }]
}

// The labels every request of the log has: what the place of the log fixes.
export function httpRequestLogLabels(props: HttpRequestLogProps): Label[] {
    const labels = httpRequestLabels()
    if (props.serviceName) {
        labels.push({ name: 'name', value: props.serviceName })
        if (props.path) {
            labels.push({ name: 'path', value: props.path })
        }
        if (props.method) {
            labels.push({ name: 'method', value: props.method })
        }
    }
    return labels
}

// The state of an HTTP request log: the filter of its place (kept in localStorage), the page of
// events, the number of failed ones, Pause, the selected row, the tab of its panel and the APIs the
// filter suggests.
// `table` is the table of the log, which the arrow keys scroll.
export function useHttpRequestLog(props: HttpRequestLogProps, table: Ref<HTMLElement | null>, options: HttpRequestLogOptions) {
    const labels = httpRequestLogLabels(props)

    const filter = reactive<HttpRequestFilter>(loadFilter(options.storageKey))
    const filters = computed(() => toEventQuery(filter, { serviceName: props.serviceName }))
    const editingFilter = ref<FilterField>()
    watch(filter, () => saveFilter(options.storageKey, filter))

    const pause = useLogPause()
    const log = useEventLog(() => {
        const { labels: filterLabels, failed, ...http } = filters.value
        return { labels: [...labels, ...(filterLabels ?? [])], http: { ...http, ...options.http }, failed }
    }, pause)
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
            shown.value = {
                result,
                failedOnly: !!query.value.failed,
                filtered: filterChips(filter, { serviceName: props.serviceName }).length > 0,
            }
        }
    }, { immediate: true })
    const result = computed(() => shown.value?.result ?? null)
    const events = computed(() => result.value?.items ?? [])
    const state = computed(() => httpRequestLogState(loadFailure.value !== null,
        shown.value && { ...shown.value, total: shown.value.result.total }))

    // While Only failed is on, the total of the log is the number. Otherwise one event is asked for,
    // whose total counts the failed requests of the same place and filter.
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

    // the tab the user picked in the panel, kept while the panel is closed
    const pickedTab = ref<RequestTab>()

    const services = useServiceList('http', !props.serviceName)
    const serviceNames = computed(() => services.value.map(s => s.name))
    // the API filter of the log of all APIs is off, but its editor starts with the first API
    function suggestService() {
        const [first] = services.value
        if (filter.service.value.length === 0 && first) {
            filter.service.value = [first.name]
        }
    }
    watch(services, suggestService, { immediate: true })

    // every filter, also Only failed
    function clearFilter() {
        Object.assign(filter, defaultFilter())
        suggestService()
    }

    const selection = useLogSelection('request', {
        ids: () => events.value.map(x => x.id),
        popoverOpen: () => editingFilter.value !== undefined,
        closePopover: () => { editingFilter.value = undefined },
        onMoved: () => scrollSelectedRowIntoView(table.value),
    })

    return {
        filter, editingFilter, clearFilter,
        paging, result, isLoading, events, paused, canPause, togglePause,
        state, loadFailure, retry, failedCount,
        pickedTab, serviceNames,
        ...selection,
    }
}
