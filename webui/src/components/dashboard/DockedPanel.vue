<script setup lang="ts">
import { inject } from 'vue'
import { useLogRole } from '@/composables/log-role'
import { detailPanelSlotId, panelSlotKey } from '@/composables/panel-slot'

// Shows its content, the detail panel of a log, at the right edge of the dashboard view (see TabbedLayout).
// The log that owns the selection in the frame of a service shows it in the right side of the service. Without that
// place (a component mounted alone) the content stays where it is written.
const place = useLogRole() === 'owner' ? `#${detailPanelSlotId}` : inject(panelSlotKey, null)
</script>

<template>
    <!-- `defer`: the place is part of the layout that is mounted together with the view, so it is not
         in the document yet. Without a place `to` is not used. -->
    <Teleport :to="place ?? 'body'" :disabled="!place" defer>
        <slot />
    </Teleport>
</template>
