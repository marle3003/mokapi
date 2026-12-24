<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useMqtt } from '@/composables/mqtt'
import { useRequestLog } from '@/composables/use-request-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import MqttRequestDetailPanel from './log/MqttRequestDetailPanel.vue'
import { mqttRequestTypes } from './requests/request-types'

const props = defineProps<{
    service: MqttService,
    clientId: string
}>()

const { formatType } = useMqtt()

const log = useRequestLog<MqttRequestLog>('mqtt', 'request', {
    get serviceName() { return props.service.name },
    get clientId() { return props.clientId },
}, useTableElement('table'))
const { requests, selectedId, select, neighbours, selectNeighbour } = log

const rows = computed(() => requests.value.map(({ event, data }) => ({
    id: event.id,
    time: event.time,
    to: { name: getRouteName('mqttRequest').value, params: { service: props.service.name, id: event.id } },
    failure: event.failure,
    type: data.type,
    request: data.request,
    response: data.response,
})))
</script>

<template>
    <event-log :log="log" noun="request" title="Connection and subscription requests" heading>
        <template #empty>
            <p>A request shows up here as soon as the client connects, subscribes or disconnects.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Request" :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge operation" :class="formatType(row.type).toLowerCase()">{{ formatType(row.type) }}</span>
                    <span class="log-name">
                        <component :is="mqttRequestTypes[row.type]?.summary" :request="row.request" :response="row.response" />
                    </span>
                </template>
            </event-table>
        </template>

        <template #panel>
            <mqtt-request-detail-panel v-if="selectedId" :service="service.name" :request-id="selectedId" :neighbours="neighbours"
                back="Requests" @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>
