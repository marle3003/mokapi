<script lang="ts">
import type { RouteLocationRaw } from 'vue-router'

// An entry of a log. A log adds what its two lines show.
export interface EventRow {
    id: string
    // of the event, shown as time of day
    time: string
    // the full view. Without one the first line is a button that selects the row.
    to?: RouteLocationRaw
    failure?: EventFailure
    // the protocol of an effect (`HTTP→`) if `failure` is its failure and not the one of the entry: it stands in front of
    // the reason, and the status of the entry stays uncolored
    failedIn?: string
    // why the entry has a warning, which is no failure: it takes the place of the second line, and its status is in the color of a warning
    warning?: string
    // the values of the columns that the log has
    service?: string
    status?: string
    // in milliseconds
    duration?: number
    deleted?: boolean
}
</script>

<script setup lang="ts" generic="Row extends EventRow">
import { computed, useId, type Ref } from 'vue'
import { failedStatusTone, failureReason, failureTone, type FailureReason, type Tone } from '@/composables/event-failure'
import { formatClock, formatDuration, usePrettyDates } from '@/composables/usePrettyDate'
import { useNow } from '@/composables/use-now'
import LogReason from './LogReason.vue'

// The table of a log with two lines per entry: what it is about, and below it either more of it or
// why it failed or has a warning. The reason takes the place of the second line.
const props = defineProps<{
    // what the composable of the log returns, see `useLogSelection`
    log: {
        selectedId: Ref<string | undefined>
        onRowClick: (e: MouseEvent, id: string) => unknown
        onLinkClick: (e: MouseEvent) => void
    }
    rows: Row[]
    // what an entry is, the header of its column, e.g. "Message"
    column: string
    // the headers of the optional columns
    serviceColumn?: string
    statusColumn?: string
    durationColumn?: boolean
    // a log whose first line says it all (the runs of one job, where the name would be the same in every row) has no second
    // line, and its status closes the row, after the duration
    oneLine?: boolean
}>()

defineSlots<{
    // the first line, inside the link or button of the row
    lead: (props: { row: Row }) => unknown
    // the second line, left out by a log without one
    detail?: (props: { row: Row }) => unknown
}>()

const selectedId = computed(() => props.log.selectedId.value)
const { format } = usePrettyDates()
// the date of a time is shown once it isn't today anymore
const now = useNow(60000)
// a view can have two logs with the same event
const idPrefix = useId()

// the reason line and its color: a failure, otherwise a warning
function reasonOf(row: Row): { reason?: FailureReason, tone?: Tone } {
    if (row.failure) {
        return { reason: failureReason(row.failure, props.statusColumn !== undefined, row.failedIn), tone: failureTone(row.failure.status) }
    }
    return row.warning ? { reason: { text: row.warning }, tone: 'warning' } : {}
}

const entries = computed(() => props.rows.map(row => ({
    row,
    time: formatClock(row.time, now.value),
    date: format(row.time),
    ...(props.oneLine ? {} : reasonOf(row)),
})))

// The status takes the color of the failure (not of one of an effect) or of the warning.
function statusTone(row: Row): Tone | undefined {
    if (row.failedIn) {
        return undefined
    }
    return failedStatusTone(row.failure) ?? (row.warning ? 'warning' : undefined)
}

// the columns after the main one that the log has
const trailing = computed(() => props.oneLine ? ['duration', 'status'] as const : ['status', 'duration'] as const)

// A status such as "EntryAlreadyExists" has no spaces: these are the places where it may wrap.
function words(status: string): string[] {
    return status.split(/(?<=[a-z])(?=[A-Z])|(?<=_)/)
}
</script>

<template>
    <table class="table dataTable selectable log-table" :class="{ 'one-line': oneLine }">
        <thead>
            <tr>
                <th scope="col" class="log-time">Time</th>
                <th scope="col" class="log-main">{{ column }}</th>
                <th v-if="serviceColumn" scope="col" class="log-service">{{ serviceColumn }}</th>
                <template v-for="column in trailing" :key="column">
                    <th v-if="column === 'status' && statusColumn" scope="col" class="log-status">{{ statusColumn }}</th>
                    <th v-else-if="column === 'duration' && durationColumn" scope="col" class="log-duration">Duration</th>
                </template>
            </tr>
        </thead>
        <tbody>
            <tr v-for="{ row, time, date, reason, tone } in entries" :key="row.id" :data-event-id="row.id"
                :class="{ deleted: row.deleted }" :aria-selected="row.id === selectedId ? 'true' : undefined"
                @click="log.onRowClick($event, row.id)">
                <td class="log-time" :title="date">{{ time }}</td>
                <td class="log-main">
                    <router-link v-if="row.to" custom :to="row.to" v-slot="{ href }">
                        <a class="log-entry" :href="href" :aria-describedby="reason ? `${idPrefix}-${row.id}` : undefined"
                            @click="log.onLinkClick">
                            <slot name="lead" :row="row" />
                        </a>
                    </router-link>
                    <!-- its click selects the row -->
                    <button v-else type="button" class="log-entry" :aria-describedby="reason ? `${idPrefix}-${row.id}` : undefined">
                        <slot name="lead" :row="row" />
                    </button>
                    <log-reason v-if="reason" :id="`${idPrefix}-${row.id}`" :reason="reason" :tone="tone" />
                    <div v-else-if="!oneLine" class="log-detail"><slot name="detail" :row="row" /></div>
                    <div class="log-time-below">{{ time }}</div>
                </td>
                <td v-if="serviceColumn" class="log-service" :title="row.service">{{ row.service }}</td>
                <template v-for="column in trailing" :key="column">
                    <td v-if="column === 'status' && statusColumn" class="log-status" :class="statusTone(row)">
                        <template v-for="(word, i) in words(row.status ?? '')" :key="i"><wbr v-if="i > 0">{{ word }}</template>
                    </td>
                    <td v-else-if="column === 'duration' && durationColumn" class="log-duration">{{ row.duration === undefined ? '' : formatDuration(row.duration) }}</td>
                </template>
            </tr>
        </tbody>
    </table>
</template>
