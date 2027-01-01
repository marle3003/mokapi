<script setup lang="ts">
import { rowFailure } from '@/composables/event-failure'
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { httpRequestRow } from '@/composables/http-request-row'
import { useServiceLog } from '@/composables/use-service-log'
import { useHttpRequestLog } from '@/composables/use-http-request-log'
import { useTableElement } from '@/composables/use-log-selection'
import { streamFormat } from '../../../../lib/http-stream'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import RequestLogFilters from './log/RequestLogFilters.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

// The streamed responses of an API (SSE, JSONL, JSON-seq). Streams are incoming requests, so
// webhook calls are left out. The filter is saved apart from the request log, so a filter set
// there doesn't silently empty this log.
//
// In the frame of a service (see `LogRole`) the log of the tab Streaming owns the selection, its panel is on the right. It leads back
// to the log below 760 px only, and the page behind Open as tab keeps its docked panel.
const props = defineProps<{ serviceName: string }>()

const log = useHttpRequestLog(props, useTableElement('table'), {
    storageKey: `http-streams-filter-${props.serviceName}`,
    http: { stream: true, webhook: false },
})
const {
    filter, editingFilter, serviceNames, events,
    selectedId, close, neighbours, selectNeighbour, pickedTab,
} = log
// a stream has no failure to filter for, so the log has no Only failed
const streamLog = { ...log, filter: undefined }

const { owner, openAsTab, back, backNarrowOnly } = useServiceLog({
    type: 'http', serviceName: () => props.serviceName, tab: 'streaming', pageRoute: 'httpServiceStreams', back: 'Streaming',
})

const rows = computed(() => events.value.map(event => {
    const data = <HttpEventData>event.data
    const response = data.response!
    const eventCount = response.eventCount ?? 0
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('httpRequest').value, params: { id: event.id } },
        failure: rowFailure(event),
        status: String(response.statusCode),
        // an open feed has no duration yet, the second line says so
        duration: data.open ? undefined : data.duration,
        method: event.traits.method,
        path: httpRequestRow(event).path,
        kind: [streamFormat(response.headers?.['Content-Type']), `${eventCount} ${eventCount === 1 ? 'event' : 'events'}`, data.open ? 'open' : undefined]
            .filter(Boolean).join(', '),
    }
}))
</script>

<template>
    <event-log :log="streamLog" noun="stream" title="Recent Streams" :open-as-tab="openAsTab">
        <template #filters>
            <request-log-filters v-model="filter" v-model:editing="editingFilter" :service-name="serviceName" :service-names="serviceNames" />
        </template>

        <template #empty>
            <p>A streamed response of {{ serviceName }} shows up here as soon as a client requests one.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Stream" status-column="Status" duration-column :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge operation" :class="row.method.toLowerCase()">{{ row.method }}</span>
                    <span class="log-name" :title="row.path">{{ row.path }}</span>
                </template>
                <template #detail="{ row }">{{ row.kind }}</template>
            </event-table>
        </template>

        <template #panel>
            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                :back="owner ? back : 'Streams'" :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
