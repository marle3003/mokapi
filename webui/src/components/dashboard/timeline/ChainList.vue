<script setup lang="ts">
import { computed } from 'vue'
import { chainDetail, chainFailure, timelineProtocols } from '@/composables/timeline'
import { fullViewLocation, type Timeline } from '@/composables/use-timeline'
import { useTableElement } from '@/composables/use-log-selection'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EventLog from '../log/EventLog.vue'
import EventTable from '../log/EventTable.vue'

// The left side of the Timeline: one entry per chain, the root of the chain in its first line, below it why the chain
// failed or what it is. The log is the owner of the selection (see `LogRole`), the chain and its details are on the right.
const props = defineProps<{ timeline: Timeline }>()
const {
    filter, protocolsOpen, toggleProtocol, markedId, pageOfRoots, onChainClick, onLinkClick,
} = props.timeline

// What `EventLog` needs besides what the Timeline offers: the chains of the page are its entries
const log = { ...props.timeline, events: props.timeline.pageOfRoots, filter: props.timeline.failedFilter }
const tableLog = { selectedId: markedId, onRowClick: onChainClick, onLinkClick }

// the table, which the Timeline scrolls the selected entry into view in
const table = useTableElement('table')
defineExpose({ table })

const reloadFailure = computed(() => props.timeline.reloadFailure.value)

const rows = computed(() => pageOfRoots.value.map(chain => ({
    id: chain.root.event.id,
    time: chain.root.event.time,
    to: fullViewLocation(chain.root.event),
    ...chainFailure(chain),
    status: chain.root.status?.text,
    chain,
})))

// The protocols menu closes when the focus leaves it, and with Escape also from a checkbox of it (the keys of a field belong
// to the field, so the keys of the log leave them alone).
function onMenuFocusOut(e: FocusEvent) {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) {
        protocolsOpen.value = false
    }
}
function onMenuKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && protocolsOpen.value) {
        e.preventDefault()
        protocolsOpen.value = false
    }
}
</script>

<template>
    <event-log :log="log" noun="chain" title="Chains" subject="Timeline" empty-title="No events yet">
        <template #filters>
            <button type="button" class="filter-toggle" :aria-pressed="filter.withEffects" @click="filter.withEffects = !filter.withEffects">
                With effects
            </button>
            <div class="dropdown" @focusout="onMenuFocusOut" @keydown="onMenuKeydown">
                <button type="button" class="btn btn-outline-secondary btn-compact dropdown-toggle"
                    aria-haspopup="true" :aria-expanded="protocolsOpen" @click="protocolsOpen = !protocolsOpen">
                    Protocols<span v-if="filter.protocols.length > 0"> ({{ filter.protocols.length }})</span>
                </button>
                <div class="dropdown-menu" :class="{ show: protocolsOpen }" role="group" aria-label="Protocols">
                    <label v-for="protocol in timelineProtocols" :key="protocol.id" class="dropdown-item">
                        <input type="checkbox" class="form-check-input me-2"
                            :checked="filter.protocols.includes(protocol.id)" @change="toggleProtocol(protocol.id)" />
                        {{ protocol.label }}
                    </label>
                </div>
            </div>
        </template>

        <template #empty>
            <p>Requests, messages, mails and job runs appear here with everything your scripts do in response. Send a request to one of your mocks to start.</p>
        </template>

        <template #notice>
            <service-load-notice v-if="reloadFailure" :state="{ status: 'failed', reason: reloadFailure }" subject="Timeline" has-service
                @retry="timeline.retry" />
        </template>

        <template #table="{ headingId }">
            <event-table ref="table" :log="tableLog" :rows="rows" column="Chain" status-column="Status" :aria-labelledby="headingId">
                <template #lead="{ row }">
                    <span class="badge bg-secondary">{{ row.chain.root.label }}</span>
                    <span class="log-name" :title="row.chain.root.title">{{ row.chain.root.title }}</span>
                </template>
                <template #detail="{ row }">{{ chainDetail(row.chain) }}</template>
            </event-table>
        </template>
    </event-log>
</template>
