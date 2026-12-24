<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useRequestLog } from '@/composables/use-request-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import KafkaRequestDetailPanel from './log/KafkaRequestDetailPanel.vue'
import { kafkaRequestTypes } from './requests/request-types'

const props = defineProps<{
    service: KafkaService,
    clientId: string
}>()

const log = useRequestLog<KafkaRequestLog>('kafka', 'request', {
    get serviceName() { return props.service.name },
    get clientId() { return props.clientId },
}, useTableElement('table'))
const { requests, selectedId, select, neighbours, selectNeighbour } = log

const rows = computed(() => requests.value.map(({ event, data }) => ({
    id: event.id,
    time: event.time,
    to: { name: getRouteName('kafkaRequest').value, params: { service: props.service.name, id: event.id } },
    status: data.response.errorCode || 'None',
    header: data.header,
    request: data.request,
    response: data.response,
})))
</script>

<template>
    <event-log :log="log" noun="request" title="Requests" heading>
        <template #description>
            This view shows requests for producer initialization, group coordination, and offset resolution
        </template>

        <template #empty>
            <p>Such a request shows up here as soon as the client sends one.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Request" status-column="Error"
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="log-name" :title="row.header.requestName">{{ row.header.requestName }}</span>
                    <span class="log-sub log-version">v{{ row.header.version }}</span>
                </template>
                <template #detail="{ row }">
                    <component :is="kafkaRequestTypes[row.header.requestKey]?.summary" :request="row.request"
                        :response="row.response" />
                </template>
            </event-table>
        </template>

        <template #panel>
            <kafka-request-detail-panel v-if="selectedId" :service="service.name" :request-id="selectedId" :neighbours="neighbours"
                back="Requests" @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>
