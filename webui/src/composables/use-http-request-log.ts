import { computed, reactive, ref, watch, type Ref } from 'vue'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useFilteredLog } from '@/composables/use-filtered-log'
import { useServiceList } from '@/composables/use-service-list'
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

// A sub tab of the detail panel
export type RequestTab = 'Response' | 'Request' | 'Headers' | 'Trace'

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

// The state of an HTTP request log: the filter of its place (kept in localStorage), its events (see
// `useFilteredLog`), the selected row, the tab of its panel and the APIs the filter suggests.
// `table` is the table of the log, which the arrow keys scroll.
export function useHttpRequestLog(props: HttpRequestLogProps, table: Ref<HTMLElement | null>, options: HttpRequestLogOptions) {
    const labels = httpRequestLogLabels(props)

    const filter = reactive<HttpRequestFilter>(loadFilter(options.storageKey))
    const filters = computed(() => toEventQuery(filter, { serviceName: props.serviceName }))
    const editingFilter = ref<FilterField>()
    watch(filter, () => saveFilter(options.storageKey, filter))

    const log = useFilteredLog(() => {
        const { labels: filterLabels, failed, ...http } = filters.value
        return { labels: [...labels, ...(filterLabels ?? [])], http: { ...http, ...options.http }, failed }
    }, {
        filtered: () => filterChips(filter, { serviceName: props.serviceName }).length > 0,
        countFailed: options.countFailed,
    })
    const { events } = log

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
        ...log,
        pickedTab, serviceNames,
        ...selection,
    }
}
