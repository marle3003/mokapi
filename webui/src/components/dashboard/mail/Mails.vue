<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { mailStatus, recipients } from '@/composables/mail'
import { useMailLog } from '@/composables/use-mail-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import MailFilters from './log/MailFilters.vue'
import MailDetailPanel from './log/MailDetailPanel.vue'

const props = defineProps<{
    service?: MailService
}>()

const log = useMailLog(props, useTableElement('table'))
const {
    context, filter, editingFilter, events, serviceNames, selectedId, select, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <SmtpEventData>event.data
    const status = mailStatus(data)
    return {
        id: event.id,
        time: event.time,
        // a rejected mail has no mail view to link to
        to: status === 'Rejected' ? undefined : { name: getRouteName('smtpMail').value, params: { id: data.messageId } },
        failure: event.failure,
        service: event.traits.name,
        status,
        duration: data.duration,
        subject: data.subject,
        addresses: data.from || data.to?.length ? `${data.from} → ${recipients(data.to)}` : '',
    }
}))
</script>

<template>
    <event-log :log="log" noun="mail" title="Recent Mails">
        <template #filters>
            <mail-filters v-model="filter" v-model:editing="editingFilter" :context="context"
                :service-names="serviceNames" />
        </template>

        <template #empty>
            <p>A mail shows up here as soon as a client sends it over SMTP.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Mail" :service-column="service ? undefined : 'Service'"
                status-column="Status" duration-column :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span v-if="row.subject" class="log-name" :title="row.subject">{{ row.subject }}</span>
                    <span v-else class="log-name log-none">no subject</span>
                </template>
                <template #detail="{ row }">{{ row.addresses }}</template>
            </event-table>
        </template>

        <template #panel>
            <mail-detail-panel v-if="selectedId" :event-id="selectedId" :neighbours="neighbours" back="Mails"
                @neighbour="selectNeighbour" @close="select(undefined)" />
        </template>
    </event-log>
</template>
