<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { getRouteName } from '@/composables/dashboard'
import { useHttpRequestLog } from '@/composables/use-http-request-log'
import { eventCountText, streamCutOffHint, isStreamCutOff } from '@/composables/http-stream-events'
import { streamFormat } from '../../../../lib/http-stream'
import Paging from '../Paging.vue'
import Loading from '@/components/Loading.vue'
import LogPauseButton from '../log/LogPauseButton.vue'
import RequestLogFilters from './log/RequestLogFilters.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

// The streamed responses of an API (SSE, JSONL, JSON-seq). Streams are incoming requests, so
// webhook calls are left out. The filter is saved apart from the request log, so a filter set
// there doesn't silently empty this log.
const props = defineProps<{ serviceName: string }>()

const table = useTemplateRef<HTMLElement>('table')
const {
    filter, editingFilter, serviceNames,
    paging, result, isLoading, events, paused, canPause, togglePause,
    selectedId, select, onRowClick, onLinkClick,
} = useHttpRequestLog(props, table, {
    storageKey: `http-streams-filter-${props.serviceName}`,
    http: { stream: true, webhook: false },
})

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
        eventCount: eventCountText(response),
        cutOff: isStreamCutOff(response.size, response.body),
    }
}))
</script>

<template>
    <div class="log-layout" :class="{ 'has-panel': selectedId }">
        <section class="card" aria-labelledby="streams">
            <div class="card-body">
                <h2 id="streams" class="card-title text-center">Recent Streams</h2>
                <div class="log-toolbar">
                    <request-log-filters v-model="filter" v-model:editing="editingFilter" :service-name="serviceName" :service-names="serviceNames" />
                    <log-pause-button v-if="canPause" :paused="paused" @toggle="togglePause" />
                </div>

                <div class="table-responsive">
                    <table ref="table" class="table dataTable selectable" data-testid="streams" aria-labelledby="streams">
                        <thead>
                            <tr>
                                <th scope="col" class="text-left col-1">Method</th>
                                <th scope="col" class="text-left col">URL</th>
                                <th scope="col" class="text-center col-1">Format</th>
                                <th scope="col" class="text-center col-1">Events</th>
                                <th scope="col" class="text-center col-1">Size</th>
                                <th scope="col" class="text-center col-2">Time</th>
                                <th scope="col" class="text-center col-1">Duration</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="row in rows" :key="row.event.id" :aria-selected="row.event.id === selectedId ? 'true' : undefined"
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
                                <td class="text-center">{{ row.format }}</td>
                                <td class="text-center" :title="row.cutOff ? streamCutOffHint : undefined">{{ row.eventCount }}</td>
                                <td class="text-center">{{ formatBytes(row.data.response?.size) }}</td>
                                <td class="text-center">{{ format(row.event.time) }}</td>
                                <td class="text-center">{{ requestDuration(row.data) }}</td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <loading v-if="isLoading && events.length === 0" />
                <Paging v-if="result"
                    :count="events.length"
                    :total="result.total"
                    v-model:current="paging.current"
                    v-model:size="paging.size"
                 />
            </div>
        </section>

        <request-detail-panel v-if="selectedId" :request-id="selectedId" @close="select(undefined)" />
    </div>
</template>

<style scoped>
.url {
    word-break: break-all;
}
</style>
