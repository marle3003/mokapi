<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { jobStatus } from '@/composables/job'
import { useJobLog } from '@/composables/use-job-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import JobFilters from './log/JobFilters.vue'
import JobDetailPanel from './log/JobDetailPanel.vue'

const log = useJobLog(useTableElement('table'))
const {
    filter, editingFilter, events, suggestions, selectedId, select, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <JobExecution>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('job').value, params: { id: event.id } },
        failure: event.failure,
        status: jobStatus(data),
        duration: data.duration,
        name: data.tags.name,
        schedule: data.schedule,
    }
}))
</script>

<template>
    <event-log :log="log" noun="run" title="Recent Jobs">
        <template #filters>
            <job-filters v-model="filter" v-model:editing="editingFilter" :suggestions="suggestions" />
        </template>

        <template #empty>
            <p>A run shows up here as soon as a job of one of your scripts starts.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Run" status-column="Status" duration-column
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="log-name" :title="row.name">{{ row.name }}</span>
                </template>
                <template #detail="{ row }">{{ row.schedule }}</template>
            </event-table>
        </template>

        <template #panel>
            <job-detail-panel v-if="selectedId" :event-id="selectedId" :neighbours="neighbours" back="Runs"
                @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>
