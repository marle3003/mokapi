<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { closeText, formatType } from '@/composables/websocket'
import { useRequestLog } from '@/composables/use-request-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import WebsocketEventDetailPanel from './log/WebsocketEventDetailPanel.vue'

const props = defineProps<{
    service: WebsocketService,
    clientId: string
}>()

const log = useRequestLog<WebsocketConnectionLog | WebsocketCloseLog>('websocket', 'connection', {
    get serviceName() { return props.service.name },
    get clientId() { return props.clientId },
}, useTableElement('table'))
const { requests: connectionEvents, selectedId, select, neighbours, selectNeighbour } = log

const rows = computed(() => connectionEvents.value.map(({ event, data }) => ({
    id: event.id,
    time: event.time,
    to: { name: getRouteName('websocketEvent').value, params: { service: props.service.name, id: event.id } },
    failure: event.failure,
    type: data.type,
    channel: data.channel,
    close: data.type === 'close' ? closeText(<WebsocketCloseLog>data) : '',
})))
</script>

<template>
    <event-log :log="log" noun="event" title="Connection events" heading>
        <template #empty>
            <p>An event shows up here as soon as the client connects or the connection is closed.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Event" :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge operation" :class="row.type">{{ formatType(row.type) }}</span>
                    <span class="log-name" :title="row.channel">{{ row.channel }}</span>
                </template>
                <template #detail="{ row }">{{ row.close }}</template>
            </event-table>
        </template>

        <template #panel>
            <websocket-event-detail-panel v-if="selectedId" :service="service" :event-id="selectedId" :neighbours="neighbours"
                back="Events" @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>
