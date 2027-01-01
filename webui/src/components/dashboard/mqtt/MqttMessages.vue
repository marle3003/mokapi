<script setup lang="ts">
import { rowFailure } from '@/composables/event-failure'
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { rawValue } from '@/composables/message-value'
import * as mqttMessageFilter from '@/composables/mqtt-message-filter'
import { useMessageLog } from '@/composables/use-message-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import MqttMessageFilters from './log/MqttMessageFilters.vue'
import MqttMessageDetailPanel from './log/MqttMessageDetailPanel.vue'

const props = defineProps<{
    service?: MqttService,
    addressName?: string
    instanceName?: string
    clientId?: string
    hideWhenEmpty?: boolean
}>()

const log = useMessageLog('mqtt', props, mqttMessageFilter, useTableElement('table'))
const {
    context, filter, editingFilter, hide, events, serviceNames, addressNames,
    entry, removeEntry, openAsTab, back, backNarrowOnly,
    selectedId, close, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <MqttMessageData>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('mqttMessage').value, params: { id: event.id } },
        failure: rowFailure(event),
        service: event.traits.name,
        topic: data.topic,
        value: rawValue(data.message),
    }
}))
</script>

<template>
    <event-log v-show="!hide" :log="log" noun="message" :title="clientId ? 'Messages' : 'Recent Messages'" :heading="!!clientId" :entry="entry" :open-as-tab="openAsTab"
        @remove-entry="removeEntry">
        <template #filters>
            <mqtt-message-filters v-model="filter" v-model:editing="editingFilter" :context="context"
                :cluster-names="serviceNames" :topic-names="addressNames" />
        </template>

        <template #empty>
            <p>A message shows up here as soon as a client or a script publishes it.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Message" :service-column="service ? undefined : 'Cluster'"
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="log-name" :title="row.topic">{{ row.topic }}</span>
                </template>
                <template #detail="{ row }">{{ row.value }}</template>
            </event-table>
        </template>

        <template #panel>
            <mqtt-message-detail-panel v-if="selectedId" :message-id="selectedId" :neighbours="neighbours" :back="back"
                :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
