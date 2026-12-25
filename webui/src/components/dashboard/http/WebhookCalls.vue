<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { getRouteName } from '@/composables/dashboard'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useFilteredLog } from '@/composables/use-filtered-log'
import { httpRequestLabels, type RequestTab } from '@/composables/use-http-request-log'
import EventLog from '../log/EventLog.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

// The webhook calls of an API, or of one webhook operation when `webhook` and `method` are given.
const props = defineProps<{
    serviceName: string
    webhook?: string
    method?: string
}>()

const labels = computed<Label[]>(() => {
    const result = [...httpRequestLabels(), { name: 'name', value: props.serviceName }]
    if (props.webhook) {
        result.push({ name: 'webhook', value: props.webhook })
    }
    if (props.method) {
        result.push({ name: 'method', value: props.method.toUpperCase() })
    }
    return result
})

const filteredLog = useFilteredLog(() => ({
    labels: labels.value,
    // an API has no single webhook trait to ask for, so ask for every call that has one
    http: { webhook: true },
}), { filtered: () => false })
const { events } = filteredLog

const { format, duration } = usePrettyDates()
const { formatStatusCode } = usePrettyHttp()

const table = useTemplateRef<HTMLElement>('table')
// the tab the user picked in the panel, kept while the panel is closed
const pickedTab = ref<RequestTab>()

function eventData(event: ServiceEvent): HttpEventData {
    return <HttpEventData>event.data
}

const selection = useLogSelection('request', {
    ids: () => events.value.map(x => x.id),
    onMoved: () => scrollSelectedRowIntoView(table.value),
})
const { selectedId, select, onRowClick, onLinkClick, neighbours, selectNeighbour } = selection
const log = { ...filteredLog, ...selection }
</script>

<template>
    <event-log :log="log" noun="call" title="Recent Webhook Calls" heading>
        <template #empty>
            <p>A call of a webhook of {{ webhook ?? serviceName }} shows up here as soon as Mokapi sends one.</p>
        </template>

        <template #table="{ headingId }">
            <div class="table-responsive">
                <table ref="table" class="table dataTable selectable plain-log-table" data-testid="webhook-calls" :aria-labelledby="headingId">
                    <thead>
                        <tr>
                            <th v-if="!webhook" scope="col" class="text-left col-2 plain-optional-narrow">Webhook</th>
                            <th scope="col" class="text-left col-1">Method</th>
                            <th scope="col" class="text-left col">URL</th>
                            <th scope="col" class="text-center col-1">Status Code</th>
                            <th scope="col" class="text-center col-2 plain-time">Time</th>
                            <th scope="col" class="text-center col-1 plain-optional">Duration</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="event in events" :key="event.id" :data-event-id="event.id" :aria-selected="event.id === selectedId ? 'true' : undefined"
                            @click="onRowClick($event, event.id)">
                            <td v-if="!webhook" class="text-left plain-optional-narrow">{{ event.traits.webhook }}</td>
                            <td class="text-left">
                                <span class="badge operation" :class="event.traits.method.toLowerCase()">
                                    {{ event.traits.method }}
                                </span>
                            </td>
                            <td>
                                <router-link custom :to="{ name: getRouteName('httpRequest').value, params: { id: event.id } }" v-slot="{ href }">
                                    <a class="row-link url" :href="href" @click="onLinkClick">{{ eventData(event).request.url }}</a>
                                </router-link>
                            </td>
                            <td class="text-center">
                                <span v-if="eventData(event).response">{{ formatStatusCode(eventData(event).response!.statusCode.toString()) }}</span>
                                <span v-else class="text-danger" :title="eventData(event).error">failed</span>
                            </td>
                            <td class="text-center">{{ format(event.time) }}</td>
                            <td class="text-center plain-optional">{{ duration(eventData(event).duration) }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>

        <template #panel>
            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                back="Calls" @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>

<style scoped>
.url {
    word-break: break-all;
}
</style>
