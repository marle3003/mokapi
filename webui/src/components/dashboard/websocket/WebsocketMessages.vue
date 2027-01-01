<script setup lang="ts">
import { rowFailure } from '@/composables/event-failure'
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { rawValue } from '@/composables/message-value'
import { directionTitle, formatAddress } from '@/composables/websocket'
import * as websocketMessageFilter from '@/composables/websocket-message-filter'
import { useMessageLog } from '@/composables/use-message-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import WebsocketMessageFilters from './log/WebsocketMessageFilters.vue'
import WebsocketMessageDetailPanel from './log/WebsocketMessageDetailPanel.vue'

const props = defineProps<{
    service?: WebsocketService,
    addressName?: string
    instanceName?: string
    clientId?: string
    hideWhenEmpty?: boolean
}>()

const log = useMessageLog('websocket', props, websocketMessageFilter, useTableElement('table'))
const {
    context, filter, editingFilter, hide, events, serviceNames, addressNames,
    entry, removeEntry, openAsTab, back, backNarrowOnly,
    selectedId, close, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <WebsocketMessageData>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('websocketMessage').value, params: { id: event.id } },
        failure: rowFailure(event),
        service: event.traits.name,
        direction: data.direction,
        channel: data.channel,
        clientAddress: formatAddress(data.client.address),
        value: rawValue(data.message),
    }
}))
</script>

<template>
    <event-log v-show="!hide" :log="log" noun="message" :title="clientId ? 'Messages' : 'Recent Messages'" :heading="!!clientId" :entry="entry" :open-as-tab="openAsTab"
        @remove-entry="removeEntry">
        <template #filters>
            <websocket-message-filters v-model="filter" v-model:editing="editingFilter" :context="context"
                :service-names="serviceNames" :channel-names="addressNames" />
        </template>

        <template #empty>
            <p>A message shows up here as soon as a client or Mokapi sends one.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Message" :service-column="service ? undefined : 'Service'"
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="log-label" :title="directionTitle(row.direction)">{{ row.direction }}</span>
                    <span class="log-name" :title="row.channel">{{ row.channel }}</span>
                    <span class="log-sub" :title="row.clientAddress">{{ row.clientAddress }}</span>
                </template>
                <template #detail="{ row }">{{ row.value }}</template>
            </event-table>
        </template>

        <template #panel>
            <websocket-message-detail-panel v-if="selectedId" :message-id="selectedId" :neighbours="neighbours" :back="back"
                :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
