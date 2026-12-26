<script setup lang="ts">
import { computed } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useLdap } from '@/composables/ldap'
import { useLdapRequestLog } from '@/composables/use-ldap-request-log'
import { useServiceLog } from '@/composables/use-service-log'
import { useTableElement } from '@/composables/use-log-selection'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'
import LdapRequestFilters from './log/LdapRequestFilters.vue'
import LdapRequestDetailPanel from './log/LdapRequestDetailPanel.vue'

const props = defineProps<{
    service?: LdapService
}>()

const { targetDn, criteria } = useLdap()

// In the frame of a service (see `LogRole`) the log of the tab Requests owns the selection, its panel is on the right. It leads back
// to the log below 760 px only, and the page behind Open as tab keeps its docked panel.
const { openAsTab, back, backNarrowOnly } = useServiceLog({
    type: 'ldap', serviceName: () => props.service?.name, tab: 'requests', pageRoute: 'ldapServiceLog', back: 'Requests',
})

const log = useLdapRequestLog(props, useTableElement('table'))
const {
    context, filter, editingFilter, events, serviceNames, selectedId, close, neighbours, selectNeighbour,
} = log

const rows = computed(() => events.value.map(event => {
    const data = <LdapEventData>event.data
    return {
        id: event.id,
        time: event.time,
        to: { name: getRouteName('ldapRequest').value, params: { id: event.id } },
        failure: event.failure,
        service: event.traits.name,
        // Unbind has no response
        status: data.response?.status ?? '-',
        duration: data.duration,
        operation: data.request.operation,
        dn: targetDn(data),
        criteria: criteria(data),
    }
}))
</script>

<template>
    <event-log :log="log" noun="request" title="Recent Requests" :open-as-tab="openAsTab">
        <template #filters>
            <ldap-request-filters v-model="filter" v-model:editing="editingFilter" :context="context"
                :service-names="serviceNames" />
        </template>

        <template #empty>
            <p>A request shows up here as soon as a client binds or searches.</p>
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="log" :rows="rows" column="Request" :service-column="service ? undefined : 'Service'"
                status-column="Status" duration-column :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge ldap operation" :class="row.operation.toLowerCase()">{{ row.operation }}</span>
                    <span v-if="row.dn" class="log-name" :title="row.dn">{{ row.dn }}</span>
                </template>
                <template #detail="{ row }">{{ row.criteria }}</template>
            </event-table>
        </template>

        <template #panel>
            <ldap-request-detail-panel v-if="selectedId" :request-id="selectedId" :neighbours="neighbours" :back="back"
                :back-narrow-only="backNarrowOnly" @neighbour="selectNeighbour" @close="close" />
        </template>
    </event-log>
</template>
