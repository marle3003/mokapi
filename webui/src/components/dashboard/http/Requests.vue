<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { formatClock, usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { getRouteName } from '@/composables/dashboard'
import { useHttpRequestLog } from '@/composables/use-http-request-log'
import { useExampleRequest } from '@/composables/use-example-request'
import { filterStorageKey } from '@/composables/http-request-filter'
import { httpRequestRow } from '@/composables/http-request-row'
import { useNow } from '@/composables/use-now'
import { useServiceLog } from '@/composables/use-service-log'
import EventLog from '../log/EventLog.vue'
import RequestLogFilters from './log/RequestLogFilters.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

const props = defineProps<{
    serviceName?: string
    path?: string
    method?: string
    // shows this visible heading instead of the hidden "Recent Requests"
    heading?: string
}>()

// In the frame of a service the log of the entry (`path` and `method`) is on the right and only opens a request. The
// log on the left shows the request and the entry that it is filtered by as a chip, see `LogRole`.
const table = useTemplateRef<HTMLElement>('table')
const log = useHttpRequestLog(props, table, {
    storageKey: () => filterStorageKey(props.serviceName, props.path, props.method),
    http: { webhook: false },
    countFailed: true,
})
const {
    filter, editingFilter, serviceNames, events, state, pickedTab,
    selectedId, close, onRowClick, onLinkClick, neighbours, selectNeighbour,
} = log

const { entry, removeEntry, openAsTab, back, backNarrowOnly } = useServiceLog({
    type: 'http',
    serviceName: () => props.serviceName,
    tab: 'requests',
    pageRoute: 'httpServiceLog',
    entry: () => props.path ? { chip: `Path: ${[props.method, props.path].filter(Boolean).join(' ')}`, name: props.path } : undefined,
    back: 'Requests',
})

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
    <event-log :log="log" noun="request" :title="heading ?? 'Recent Requests'" :heading="!!heading" :entry="entry" :open-as-tab="openAsTab"
        @remove-entry="removeEntry">
        <template #filters>
            <request-log-filters v-model="filter" v-model:editing="editingFilter" :service-name="serviceName" :service-names="serviceNames" />
        </template>

        <template #empty>
            <p>A request to {{ serviceName || 'a mocked API' }} shows up here as soon as it arrives{{ command ? ', for example:' : '.' }}</p>
            <pre v-if="command">{{ command }}</pre>
        </template>

        <template #table="{ headingId }">
            <table ref="table" class="table dataTable selectable log-table request-table" data-testid="requests" :aria-labelledby="headingId">
                <thead>
                    <tr>
                        <th scope="col" class="log-time">Time</th>
                        <th scope="col" class="request-target">Request</th>
                        <th v-if="!serviceName" scope="col" class="request-api">API</th>
                        <th scope="col" class="request-status">Status</th>
                        <th scope="col" class="log-duration">Duration</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="row in rows" :key="row.event.id" :data-event-id="row.event.id" :aria-selected="row.event.id === selectedId ? 'true' : undefined"
                        @click="onRowClick($event, row.event.id)">
                        <td class="log-time" :title="row.date">{{ row.time }}</td>
                        <td class="request-target">
                            <router-link custom :to="{ name: getRouteName('httpRequest').value, params: { id: row.event.id } }" v-slot="{ href }">
                                <a class="request-link" :href="href" :title="row.url" @click="onLinkClick"
                                    :aria-describedby="row.reason ? `request-reason-${row.event.id}` : undefined">
                                    <span class="badge operation" :class="row.event.traits.method.toLowerCase()">{{ row.event.traits.method }}</span>
                                    <span class="request-path">{{ row.path }}<span class="request-query">{{ row.query }}</span></span>
                                    <span v-for="flag in row.flags" :key="flag" class="request-flag" :title="flag">{{ flag }}</span>
                                </a>
                            </router-link>
                            <div class="log-time-below" aria-hidden="true">{{ row.time }}</div>
                            <div v-if="row.reason" :id="`request-reason-${row.event.id}`" class="request-reason problem-failure" :class="row.reasonTone">
                                {{ row.reason }}
                            </div>
                        </td>
                        <td v-if="!serviceName" class="request-api" :title="row.event.traits.name">{{ row.event.traits.name }}</td>
                        <td class="request-status" :title="row.statusText">
                            <span :class="row.statusTone && ['problem-status', row.statusTone]">{{ row.statusCode }}<span class="request-status-text">{{ row.statusText?.slice(String(row.statusCode).length) }}</span></span>
                        </td>
                        <td class="log-duration">{{ row.duration }}</td>
                    </tr>
                </tbody>
            </table>
        </template>

        <template #panel>
            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                :back="back" :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
