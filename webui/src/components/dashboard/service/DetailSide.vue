<script setup lang="ts">
import { provide } from 'vue'
import { detailPanelSlotId, panelSlotKey } from '@/composables/panel-slot'

// The right side of a service: the entry (path, topic, ...) or the overview, with its own scroll. A log inside it
// shows its panel in the place below, over the entry, with a button back, whatever the room is
// (see `useCoveringPanel`). Where there is room for one side only, `backLabel` names the list that the
// button above the title leads to.
defineProps<{
    // names the region: the entry or "Overview"
    label: string
    // another entry mounts its view again, with the scroll position at the top
    entryKey?: string
    backLabel?: string
}>()

defineEmits<{ back: [] }>()

provide(panelSlotKey, `#${detailPanelSlotId}`)
</script>

<template>
    <section class="detail-side" :aria-label="label">
        <div :key="entryKey" class="detail-scroll">
            <button v-if="backLabel" type="button" class="btn btn-outline-secondary btn-compact detail-back" @click="$emit('back')">
                <i class="bi bi-arrow-left" aria-hidden="true"></i> {{ backLabel }}
            </button>
            <slot />
        </div>
        <div :id="detailPanelSlotId" class="detail-panel-place"></div>
    </section>
</template>
