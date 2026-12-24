<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { formatClock, usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { getRouteName } from '@/composables/dashboard'
import { useHttpRequestLog } from '@/composables/use-http-request-log'
import { useExampleRequest } from '@/composables/use-example-request'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import { filterStorageKey } from '@/composables/http-request-filter'
import { httpRequestRow } from '@/composables/http-request-row'
import { useNow } from '@/composables/use-now'
import Paging from '../Paging.vue'
import LogPauseButton from '../log/LogPauseButton.vue'
import RequestLogFilters from './log/RequestLogFilters.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

const props = defineProps<{
    serviceName?: string
    path?: string
    method?: string
}>()

const table = useTemplateRef<HTMLElement>('table')
const {
    filter, editingFilter, clearFilter, serviceNames,
    paging, result, events, paused, canPause, togglePause,
    state, loadFailure, retry, failedCount, pickedTab,
    selectedId, select, onRowClick, onLinkClick, neighbours, selectNeighbour,
} = useHttpRequestLog(props, table, {
    storageKey: filterStorageKey(props.serviceName, props.path, props.method),
    http: { webhook: false },
    countFailed: true,
})

useCoveringPanel(useTemplateRef<HTMLElement>('log'), selectedId)
const command = useExampleRequest(props, () => serviceNames.value, () => state.value === 'empty')
const { formatStatusCode } = usePrettyHttp()
const { format } = usePrettyDates()
// the date of a time is shown once it isn't today anymore
const now = useNow(60000)

const rows = computed(() => events.value.map(event => {
    const data = event.data as HttpEventData
    return {
        ...httpRequestRow(event),
        event,
        url: data.request.url,
        time: formatClock(event.time, now.value),
        date: format(event.time),
        statusCode: data.response?.statusCode,
        statusText: data.response && formatStatusCode(data.response.statusCode.toString()),
    }
}))
</script>

<template>
    <div ref="log" class="request-log" :class="{ 'has-panel': selectedId }">
        <div class="log-toolbar">
            <button type="button" class="only-failed" :aria-pressed="filter.failed" @click="filter.failed = !filter.failed">
                Only failed
                <b v-if="failedCount !== undefined" :class="{ 'has-failed': failedCount > 0 }">{{ failedCount }}</b>
            </button>
            <request-log-filters v-model="filter" v-model:editing="editingFilter" :service-name="serviceName" :service-names="serviceNames" />
            <log-pause-button v-if="canPause" :paused="paused" @toggle="togglePause" />
        </div>

        <div class="log-layout" :class="{ 'has-panel': selectedId }">
            <section class="card" aria-labelledby="requests">
                <div class="card-body">
                    <h2 id="requests" class="visually-hidden">Recent Requests</h2>

                    <p v-if="state === 'loading'" class="log-state" role="status">Loading requests...</p>
                    <div v-else-if="state === 'failed'" class="log-state" role="alert">
                        <h3>Requests could not be loaded</h3>
                        <p>{{ loadFailure }}</p>
                        <button type="button" class="btn btn-outline-secondary btn-compact" @click="retry">Try again</button>
                    </div>
                    <div v-else-if="state === 'empty'" class="log-state">
                        <h3>No requests yet</h3>
                        <p>A request to {{ serviceName || 'a mocked API' }} shows up here as soon as it arrives{{ command ? ', for example:' : '.' }}</p>
                        <pre v-if="command">{{ command }}</pre>
                    </div>
                    <div v-else-if="state === 'nothing-failed'" class="log-state">
                        <h3>Nothing failed</h3>
                        <button type="button" class="btn btn-outline-secondary btn-compact" @click="filter.failed = false">Show all requests</button>
                    </div>
                    <div v-else-if="state === 'no-match'" class="log-state">
                        <h3>No request matches the filter</h3>
                        <button type="button" class="btn btn-outline-secondary btn-compact" @click="clearFilter">Clear filter</button>
                    </div>

                    <template v-else>
                        <table ref="table" class="table dataTable selectable request-table" data-testid="requests" aria-labelledby="requests">
                            <thead>
                                <tr>
                                    <th scope="col" class="request-time">Time</th>
                                    <th scope="col" class="request-target">Request</th>
                                    <th v-if="!serviceName" scope="col" class="request-api">API</th>
                                    <th scope="col" class="request-status">Status</th>
                                    <th scope="col" class="request-duration">Duration</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="row in rows" :key="row.event.id" :aria-selected="row.event.id === selectedId ? 'true' : undefined"
                                    @click="onRowClick($event, row.event.id)">
                                    <td class="request-time" :title="row.date">{{ row.time }}</td>
                                    <td class="request-target">
                                        <router-link custom :to="{ name: getRouteName('httpRequest').value, params: { id: row.event.id } }" v-slot="{ href }">
                                            <a class="request-link" :href="href" :title="row.url" @click="onLinkClick"
                                                :aria-describedby="row.reason ? `request-reason-${row.event.id}` : undefined">
                                                <span class="badge operation" :class="row.event.traits.method.toLowerCase()">{{ row.event.traits.method }}</span>
                                                <span class="request-path">{{ row.path }}<span class="request-query">{{ row.query }}</span></span>
                                                <span v-for="flag in row.flags" :key="flag" class="request-flag" :title="flag">{{ flag }}</span>
                                            </a>
                                        </router-link>
                                        <div class="request-time-below" aria-hidden="true">{{ row.time }}</div>
                                        <div v-if="row.reason" :id="`request-reason-${row.event.id}`" class="request-reason problem-failure" :class="row.reasonTone">
                                            {{ row.reason }}
                                        </div>
                                    </td>
                                    <td v-if="!serviceName" class="request-api" :title="row.event.traits.name">{{ row.event.traits.name }}</td>
                                    <td class="request-status" :title="row.statusText">
                                        <span :class="row.statusTone && ['problem-status', row.statusTone]">{{ row.statusCode }}<span class="request-status-text">{{ row.statusText?.slice(String(row.statusCode).length) }}</span></span>
                                    </td>
                                    <td class="request-duration">{{ row.duration }}</td>
                                </tr>
                            </tbody>
                        </table>

                        <Paging v-if="result"
                            :count="events.length"
                            :total="result.total"
                            v-model:current="paging.current"
                            v-model:size="paging.size"
                         />
                    </template>
                </div>
            </section>

            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                back="Requests" @neighbour="selectNeighbour" @close="select(undefined)" />
        </div>
    </div>
</template>
