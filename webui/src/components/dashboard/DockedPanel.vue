<script setup lang="ts">
import { inject } from 'vue'
import { panelSlotKey } from '@/composables/panel-slot'

// Shows its content, the detail panel of a log, at the right edge of the dashboard view (see TabbedLayout).
// Without that place (a component mounted alone) the content stays where it is written.
const place = inject(panelSlotKey, null)
</script>

<template>
    <!-- `defer`: the place is part of the layout that is mounted together with the view, so it is not
         in the document yet. Without a place `to` is not used. -->
    <Teleport :to="place ?? 'body'" :disabled="!place" defer>
        <slot />
    </Teleport>
</template>
