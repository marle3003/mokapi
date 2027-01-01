<script setup lang="ts">
import { computed, useId } from 'vue'
import ServiceLoadNotice from '@/components/dashboard/ServiceLoadNotice.vue'
import { failureTone, rowFailure } from '@/composables/event-failure'
import { failedLastTarget, statusOfFailure, useFailedLast, type FailedLastType } from '@/composables/failed-last'
import { describeEvent } from '@/composables/timeline'
import { formatClock } from '@/composables/usePrettyDate'

// The last failed requests, messages or mails of a service and why they failed, in the overview. A click opens the
// failure in the tab of its log. The data reloads like a log. The type `job` is for the runs of all jobs, without a service.
const props = defineProps<{
    type: FailedLastType
    serviceName?: string
}>()

const headingId = useId()
const { state, events, error, hasData, retry, log } = useFailedLast(props.type, () => props.serviceName ?? '')

const rows = computed(() => events.value.map(event => {
    const { method, target, title } = describeEvent(event)
    return {
        id: event.id,
        time: formatClock(event.time, Date.now()),
        method,
        name: target ?? title,
        status: statusOfFailure(event.failure!.status),
        statusText: event.failure!.status,
        reason: rowFailure(event)!.reason,
        tone: failureTone(event.failure!.status),
        to: failedLastTarget(props.type, props.serviceName ?? '', event.id),
    }
}))

// a failed reload keeps the failures, the notice then sits above them
const notice = computed(() => error.value !== undefined
    ? { status: 'failed' as const, reason: error.value }
    : { status: 'loading' as const })
</script>

<template>
    <section class="failed-last" :aria-labelledby="headingId">
        <h2 :id="headingId">Failed last</h2>

        <service-load-notice v-if="state === 'loading' || state === 'failed' || error !== undefined" :state="notice" subject="the last failures"
            :has-service="hasData" @retry="retry" />

        <ul v-if="state === 'list'" class="failed-last-list" :aria-labelledby="headingId">
            <li v-for="row in rows" :key="row.id" class="failed-row" :class="`failed-${row.tone}`">
                <span class="failed-time">{{ row.time }}</span>
                <span class="failed-what">
                    <router-link :to="row.to"><span v-if="row.method" class="badge operation" :class="row.method.toLowerCase()">{{ row.method }}</span>{{ ' ' }}{{ row.name }}</router-link>
                    <span v-if="row.reason" class="failed-reason">{{ row.reason }}</span>
                </span>
                <span class="failed-status" :title="row.statusText">{{ row.status }}</span>
            </li>
        </ul>
        <p v-else-if="state === 'nothing-failed'" class="failed-note">{{ log.nothingFailed }}</p>
        <p v-else-if="state === 'no-requests'" class="failed-note">No {{ log.noun }} yet.</p>
    </section>
</template>

<style scoped>
/* The section is a container, so the rows follow its width and not the window: the right side is as wide as it is. It holds
   no dialog that containment could trap. */
.failed-last {
    container: failed-last / inline-size;
}
.failed-last h2 {
    margin: 0 0 .5rem;
    font-size: .9rem;
    font-weight: 600;
}
.failed-note {
    margin: 0;
    color: var(--layout-text-muted);
    font-size: .85rem;
}
.failed-last-list {
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: .9rem;
}
.failed-row {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: "time what status";
    gap: 0 .75rem;
    padding: .375rem 0;
    border-bottom: 1px solid var(--layout-row-separator);
}
.failed-row:last-child {
    border-bottom: 0;
}
.failed-time {
    grid-area: time;
    color: var(--layout-text-muted);
    font-variant-numeric: tabular-nums;
}
.failed-what {
    grid-area: what;
    min-width: 0;
}
.failed-what a {
    color: inherit;
    overflow-wrap: anywhere;
}
.failed-what a:hover {
    text-decoration: underline;
}
.failed-reason {
    display: block;
    font-size: .8rem;
    overflow-wrap: anywhere;
    color: var(--layout-status-error);
}
.failed-status {
    grid-area: status;
    text-align: right;
    font-weight: 600;
    color: var(--layout-status-error);
}
/* a mistake of the client is a warning, not an error */
.failed-warning .failed-reason,
.failed-warning .failed-status {
    color: var(--layout-status-other);
}
/* little room: the time and the status share the first line, the request and its reason have the width of the second */
@container failed-last (max-width: 480px) {
    .failed-row {
        grid-template-columns: minmax(0, 1fr) auto;
        grid-template-areas: "time status" "what what";
    }
}
</style>
