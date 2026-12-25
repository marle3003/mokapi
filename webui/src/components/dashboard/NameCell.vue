<script setup lang="ts">
import PinButton from '@/components/dashboard/layout/PinButton.vue'
import type { RouteLocationRaw } from 'vue-router'

// The first cell of a table of paths, topics or channels: the name as a link (the slot) and the star
// that pins it. The star has a column of its own, so a long name wraps beside it and never runs under it.
defineProps<{
    to: RouteLocationRaw
    // names the star: "Pin <label>"
    label: string
}>()
</script>

<template>
    <td>
        <div class="name-cell">
            <div class="name-cell-text">
                <slot />
            </div>
            <pin-button :to="to" :label="label" />
        </div>
    </td>
</template>

<style scoped>
.name-cell {
    display: flex;
    align-items: flex-start;
    gap: .25rem;
}
.name-cell-text {
    flex: 1 1 0;
    min-width: 0;
}
.name-cell :deep(.pin-button) {
    margin-top: -1px;
}
</style>
