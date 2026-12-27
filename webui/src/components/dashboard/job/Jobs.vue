<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { jobStatus, runSummary } from '@/composables/job'
import type { LogPause } from '@/composables/log-pause'
import { useJobLog, type LogJob } from '@/composables/use-job-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import JobFilters from './log/JobFilters.vue'
import JobDetailPanel from './log/JobDetailPanel.vue'

// The runs of all jobs, or of one job. In the frame of the Jobs page (see `LogRole`) the log on the left owns the selection and
// shows its job as a chip, the log in the job (role opener) has one line per row and opens a run on the left.
const props = defineProps<{
    // the job whose runs the log shows
    job?: LogJob
    // the pause of the bars of the job, they stand still with the log
    pause?: LogPause
}>()

const log = useJobLog(useTableElement('table'), props)
const {
    context, filter, editingFilter, events, suggestions, selectedId, close, neighbours, selectNeighbour,
    entry, removeEntry, back, backNarrowOnly, oneLine,
} = log

// What the view of a job needs of its log: to open the run of a bar on the right page, and whether Only failed is on.
defineExpose({ openBar: log.openBar, onlyFailed: computed(() => filter.failed) })

const rows = computed(() => events.value.map(event => {
    const data = <JobExecution>event.data
    const summary = runSummary(event)
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('job').value, params: { id: event.id } },
        // a run that failed without an exception (only console.error) has no failure of the event
        failure: event.failure ?? (summary.tone === 'error' ? { status: 'Error', reason: summary.text } : undefined),
        warning: summary.tone === 'warning' ? summary.text : undefined,
        status: jobStatus(data),
        duration: data.duration,
        name: data.tags.name,
        schedule: data.schedule,
        summary,
    }
}))
</script>

<template>
    <event-log :log="log" noun="run" title="Recent Jobs" :entry="entry" no-match-title="Nothing matches the filter"
        @remove-entry="removeEntry">
        <template #filters>
            <job-filters v-model="filter" v-model:editing="editingFilter" :context="context" :suggestions="suggestions" />
        </template>

        <template #empty>
            <p>A run shows up here as soon as a job of one of your scripts starts.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Run" status-column="Status" duration-column :one-line="oneLine"
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span v-if="oneLine" class="log-name" :class="`run-${row.summary.tone}`" :title="row.summary.text">{{ row.summary.text }}</span>
                    <template v-else>
                        <span class="log-name" :title="row.name">{{ row.name }}</span>
                        <span class="log-schedule">{{ row.schedule }}</span>
                    </template>
                </template>
                <template #detail="{ row }">{{ row.summary.text }}</template>
            </event-table>
        </template>

        <template #panel>
            <job-detail-panel v-if="selectedId" :event-id="selectedId" :neighbours="neighbours" :back="back"
                :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
