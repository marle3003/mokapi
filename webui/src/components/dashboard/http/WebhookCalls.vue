<script setup lang="ts">
import { computed, ref } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useLogRole } from '@/composables/log-role'
import { scrollSelectedRowIntoView, useLogSelection, useTableElement } from '@/composables/use-log-selection'
import { useRemoveEntry } from '@/composables/use-remove-entry'
import { useFilteredLog } from '@/composables/use-filtered-log'
import { httpRequestLabels, type RequestTab } from '@/composables/use-http-request-log'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import RequestDetailPanel from './log/RequestDetailPanel.vue'

// The webhook calls of an API, or of one webhook operation when `webhook` and `method` are given.
//
// In the frame of a service (see `LogRole`) the calls on the left own the selection and show the webhook that filters them as a
// chip. The calls in the view of a webhook, or on the right of the tab Webhooks, only open a call.
const props = defineProps<{
    serviceName: string
    webhook?: string
    method?: string
}>()

const owner = useLogRole() === 'owner'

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

const table = useTableElement('table')
// the tab the user picked in the panel, kept while the panel is closed
const pickedTab = ref<RequestTab>()

const selection = useLogSelection('request', {
    ids: () => events.value.map(x => x.id),
    onMoved: () => scrollSelectedRowIntoView(table.value),
    page: () => filteredLog.paging.current,
})
const { selectedId, close, neighbours, selectNeighbour } = selection
const log = { ...filteredLog, ...selection }

const entry = computed(() => owner && props.webhook ? `Webhook: ${[props.method?.toUpperCase(), props.webhook].filter(Boolean).join(' ')}` : undefined)
const removeEntry = useRemoveEntry('http', () => props.serviceName, 'webhooks')

const rows = computed(() => events.value.map(event => {
    const data = <HttpEventData>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('httpRequest').value, params: { id: event.id } },
        failure: event.failure,
        // a call that got no answer has no status
        status: data.response ? String(data.response.statusCode) : 'failed',
        duration: data.duration,
        method: event.traits.method,
        webhook: event.traits.webhook,
        url: data.request.url,
    }
}))
</script>

<template>
    <!-- the log on the left is named differently from the one on the right, they can be on the page together -->
    <event-log :log="log" noun="call" :title="owner ? 'Webhook Calls' : 'Recent Webhook Calls'" :heading="!owner" :entry="entry" @remove-entry="removeEntry">
        <template #empty>
            <p>A call of a webhook of {{ webhook ?? serviceName }} shows up here as soon as Mokapi sends one.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Call" status-column="Status" duration-column :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge operation" :class="row.method.toLowerCase()">{{ row.method }}</span>
                    <span class="log-name" :title="row.webhook">{{ row.webhook }}</span>
                </template>
                <template #detail="{ row }">{{ row.url }}</template>
            </event-table>
        </template>

        <template #panel>
            <request-detail-panel v-if="selectedId" v-model:picked-tab="pickedTab" :request-id="selectedId" :neighbours="neighbours"
                :back="webhook ?? 'Webhooks'" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
