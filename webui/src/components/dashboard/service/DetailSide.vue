<script setup lang="ts">
import type { LogRole } from '@/composables/log-role'
import { detailPanelSlotId } from '@/composables/panel-slot'
import LogRoleScope from './LogRoleScope.vue'

// The right side of a service: the entry (path, topic, ...) or the overview, with its own scroll. The panel of the log
// on the left (see `LogRole`) is shown in the place below, over the entry, which stays mounted but hidden behind it. Where
// there is room for one side only, `backLabel` names the list that the button above the title leads to.
defineProps<{
    // names the region: the entry or "Overview"
    label: string
    // another entry mounts its view again, with the scroll position at the top
    entryKey?: string
    backLabel?: string
    // what the logs of the entry or of the side of a tab may do
    logRole?: LogRole
}>()

defineEmits<{ back: [] }>()
</script>

<template>
    <section class="detail-side" :aria-label="label">
        <div :key="entryKey" class="detail-scroll">
            <button v-if="backLabel" type="button" class="btn btn-outline-secondary btn-compact detail-back" @click="$emit('back')">
                <i class="bi bi-arrow-left" aria-hidden="true"></i> {{ backLabel }}
            </button>
            <log-role-scope :key="logRole ?? 'none'" :role="logRole">
                <slot />
            </log-role-scope>
        </div>
        <div :id="detailPanelSlotId" class="detail-panel-place"></div>
    </section>
</template>
