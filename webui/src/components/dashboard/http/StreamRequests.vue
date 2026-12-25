<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { getRouteName } from '@/composables/dashboard'
import { useHttpRequestLog } from '@/composables/use-http-request-log'
import { streamFormat } from '../../../../lib/http-stream'
import EventLog from '../log/EventLog.vue'
import RequestLogFilters from './log/RequestLogFilters.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

// The streamed responses of an API (SSE, JSONL, JSON-seq). Streams are incoming requests, so
// webhook calls are left out. The filter is saved apart from the request log, so a filter set
// there doesn't silently empty this log.
const props = defineProps<{ serviceName: string }>()

const table = useTemplateRef<HTMLElement>('table')
const log = useHttpRequestLog(props, table, {
    storageKey: `http-streams-filter-${props.serviceName}`,
    http: { stream: true, webhook: false },
})
const {
    filter, editingFilter, serviceNames, events,
    selectedId, select, onRowClick, onLinkClick, neighbours, selectNeighbour, pickedTab,
} = log
// a stream has no failure to filter for, so the log has no Only failed
const streamLog = { ...log, filter: undefined }

const { format, requestDuration } = usePrettyDates()
const { format: formatBytes } = usePrettyBytes()

function eventData(event: ServiceEvent): HttpEventData {
    return <HttpEventData>event.data
}

const rows = computed(() => events.value.map(event => {
    const data = eventData(event)
    const response = data.response!
    return {
        event,
        data,
        format: streamFormat(response.headers?.['Content-Type']),
        eventCount: response.eventCount ?? 0,
    }
}))
</script>

<template>
    <event-log :log="streamLog" noun="stream" title="Recent Streams">
        <template #filters>
            <request-log-filters v-model="filter" v-model:editing="editingFilter" :service-name="serviceName" :service-names="serviceNames" />
        </template>

        <template #empty>
            <p>A streamed response of {{ serviceName }} shows up here as soon as a client requests one.</p>
        </template>

        <template #table="{ headingId }">
            <div class="table-responsive">
                <table ref="table" class="table dataTable selectable plain-log-table" data-testid="streams" :aria-labelledby="headingId">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left col-1">Method</th>
                            <th scope="col" class="text-left col">URL</th>
                            <th scope="col" class="text-center col-1 plain-optional-narrow">Format</th>
                            <th scope="col" class="text-center col-1 plain-optional-narrow">Events</th>
                            <th scope="col" class="text-center col-1 plain-optional">Size</th>
                            <th scope="col" class="text-center col-2 plain-time">Time</th>
                            <th scope="col" class="text-center col-1 plain-optional">Duration</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="row in rows" :key="row.event.id" :data-event-id="row.event.id" :aria-selected="row.event.id === selectedId ? 'true' : undefined"
                            @click="onRowClick($event, row.event.id)">
                            <td class="text-left">
                                <span class="badge operation" :class="row.event.traits.method.toLowerCase()">
                                    {{ row.event.traits.method }}
                                </span>
                            </td>
                            <td>
                                <router-link custom :to="{ name: getRouteName('httpRequest').value, params: { id: row.event.id } }" v-slot="{ href }">
                                    <a class="row-link url" :href="href" @click="onLinkClick">{{ row.data.request.url }}</a>
                                </router-link>
                            </td>
                            <td class="text-center plain-optional-narrow">{{ row.format }}</td>
                            <td class="text-center plain-optional-narrow">{{ row.eventCount }}</td>
                            <td class="text-center plain-optional">{{ formatBytes(row.data.response?.size) }}</td>
                            <td class="text-center">{{ format(row.event.time) }}</td>
                            <td class="text-center plain-optional">{{ requestDuration(row.data) }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>

        <template #panel>
            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                back="Streams" @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>

<style scoped>
.url {
    word-break: break-all;
}
</style>
