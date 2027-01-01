<script setup lang="ts">
import { rowFailure } from '@/composables/event-failure'
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { messageKey } from '@/composables/kafka'
import { rawValue } from '@/composables/message-value'
import * as kafkaMessageFilter from '@/composables/kafka-message-filter'
import { useMessageLog } from '@/composables/use-message-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import KafkaMessageFilters from './log/KafkaMessageFilters.vue'
import KafkaMessageDetailPanel from './log/KafkaMessageDetailPanel.vue'

const props = defineProps<{
    service?: KafkaService,
    addressName?: string
    instanceName?: string
    clientId?: string
    hideWhenEmpty?: boolean
}>()

const log = useMessageLog('kafka', props, kafkaMessageFilter, useTableElement('table'))
const {
    context, filter, editingFilter, hide, events, serviceNames, addressNames,
    entry, removeEntry, openAsTab, back, backNarrowOnly,
    selectedId, close, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <KafkaMessageData>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('kafkaMessage').value, params: { id: event.id } },
        failure: rowFailure(event),
        service: event.traits.name,
        deleted: data.deleted,
        topic: data.topic,
        key: messageKey(data.key),
        value: rawValue(data.message),
    }
}))
</script>

<template>
    <event-log v-show="!hide" :log="log" noun="message" :title="clientId ? 'Messages' : 'Recent Messages'" :heading="!!clientId" :entry="entry" :open-as-tab="openAsTab"
        @remove-entry="removeEntry">
        <template #filters>
            <kafka-message-filters v-model="filter" v-model:editing="editingFilter" :context="context"
                :cluster-names="serviceNames" :topic-names="addressNames" />
        </template>

        <template #empty>
            <p>A message shows up here as soon as a client or a script produces it to a topic.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Message" :service-column="service ? undefined : 'Cluster'"
                :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="log-name" :title="row.topic">{{ row.topic }}</span>
                    <span v-if="row.key" class="log-sub" :title="row.key">{{ row.key }}</span>
                </template>
                <template #detail="{ row }">{{ row.value }}</template>
            </event-table>
        </template>

        <template #panel>
            <kafka-message-detail-panel v-if="selectedId" :message-id="selectedId" :neighbours="neighbours" :back="back"
                :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
