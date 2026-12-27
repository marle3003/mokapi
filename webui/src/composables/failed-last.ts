import { computed } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { logLabel, serviceRoute } from '@/composables/breadcrumb'
import { loadFailureText } from '@/composables/use-filtered-log'
import { httpRequestLogLabels } from '@/composables/use-http-request-log'
import { ldapRequestLogLabels } from '@/composables/use-ldap-request-log'
import { useLiveEvents } from '@/composables/use-live-events'
import { mailLogLabels } from '@/composables/use-mail-log'
import { messageLogLabels } from '@/composables/use-message-log'
import { tabHash } from '@/composables/service-tabs'
import { runLink } from '@/composables/job-sides'
import { jobLogLabels } from '@/composables/use-job-log'
import * as kafkaMessageFilter from '@/composables/kafka-message-filter'
import * as mqttMessageFilter from '@/composables/mqtt-message-filter'
import * as websocketMessageFilter from '@/composables/websocket-message-filter'
import type { HttpEventFilter } from '@/types/dashboard'

// The last failures of a service, for its overview: the events of its main log that failed, and a click opens the
// failure in the tab of that log. A webhook call is no request of the service, and a request without a failure of the
// log filter is no failure of the service, so each protocol says which events its log shows.
// The overview of the Jobs page works the same way for the runs of all jobs (`job`), which have no service.

export const failedLastSize = 5

export type FailedLastType = ServiceType | 'job'

// What the log of a service asks for, and where a click on one of its events leads to
interface FailedLastLog {
    labels: Label[]
    http?: HttpEventFilter
    // the tab of the log, and the key of its selected row in the address
    tab: string
    selection: string
    // what the log holds, "No requests yet."
    noun: string
    // what is said if the log has events but none of them failed
    nothingFailed: string
}

const messageFilters = { kafka: kafkaMessageFilter, mqtt: mqttMessageFilter, websocket: websocketMessageFilter }

export function failedLastLog(type: FailedLastType, serviceName = ''): FailedLastLog {
    if (type === 'job') {
        return { labels: jobLogLabels(), tab: 'runs', selection: 'job', noun: 'runs', nothingFailed: 'No run failed.' }
    }
    const noun = logLabel(type).toLowerCase()
    const nothingFailed = 'Nothing failed.'
    switch (type) {
        case 'http':
            return { labels: httpRequestLogLabels({ serviceName }), http: { webhook: false }, tab: 'requests', selection: 'request', noun, nothingFailed }
        case 'ldap':
            return { labels: ldapRequestLogLabels({ service: { name: serviceName } }), tab: 'requests', selection: 'request', noun, nothingFailed }
        case 'mail':
            return { labels: mailLogLabels({ service: { name: serviceName } }), tab: 'mails', selection: 'message', noun, nothingFailed }
        default:
            return {
                labels: messageLogLabels(type, { service: { name: serviceName } }, messageFilters[type]), tab: 'messages', selection: 'message', noun, nothingFailed,
            }
    }
}

export function failedLastTarget(type: FailedLastType, serviceName: string, eventId: string): RouteLocationRaw {
    if (type === 'job') {
        return runLink(eventId, undefined, {})
    }
    const { tab, selection } = failedLastLog(type, serviceName)
    return { ...serviceRoute(type, serviceName), query: { [selection]: eventId }, hash: tabHash(tab) }
}

// The column of the status is narrow: an HTTP status is its code (the reason below it says more), the other statuses
// are words already ("Rejected", "Script error").
export function statusOfFailure(status: string): string {
    return /^\d{3}\b/.exec(status)?.[0] ?? status
}

export type FailedLastState = 'loading' | 'failed' | 'list' | 'nothing-failed' | 'no-requests'

// What the overview says under "Failed last". `failures` and `events` are the totals of the two requests, none while a
// request has no answer. The number of events of the service tells "No requests yet." from "Nothing failed.". The
// counters of the service would be wrong for that, because the event store forgets old events.
export function failedLastState({ loadFailed, failures, events }: { loadFailed: boolean, failures?: number, events?: number }): FailedLastState {
    if (loadFailed) {
        return 'failed'
    }
    if (failures === undefined) {
        return 'loading'
    }
    if (failures > 0) {
        return 'list'
    }
    if (events === undefined) {
        return 'loading'
    }
    return events > 0 ? 'nothing-failed' : 'no-requests'
}

// The failed events of the main log of the service, newest first, reloaded like the log. Only a service without any
// failure asks for its events at all.
export function useFailedLast(type: FailedLastType, serviceName: () => string) {
    const log = computed(() => failedLastLog(type, serviceName()))
    const query = () => ({ labels: log.value.labels, http: log.value.http, page: 1 })

    const failures = useLiveEvents(() => ({ ...query(), failed: true, size: failedLastSize }))
    const total = computed(() => failures.hasData.value ? failures.result.value?.total : undefined)

    const anything = useLiveEvents(() => total.value === 0 ? { ...query(), size: 1 } : undefined)

    // a failed reload keeps what is on screen
    const loadFailed = computed(() => !failures.hasData.value && failures.error.value !== null)
    const state = computed(() => failedLastState({
        loadFailed: loadFailed.value,
        failures: total.value,
        events: total.value === 0 && anything.hasData.value ? anything.result.value?.total : undefined,
    }))
    const events = computed(() => total.value ? failures.result.value?.items ?? [] : [])

    return {
        state,
        events,
        hasData: failures.hasData,
        error: computed(() => failures.error.value === null ? undefined : loadFailureText(failures.error.value)),
        retry: failures.retry,
        log,
    }
}
