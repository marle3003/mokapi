<script setup lang="ts">
import { nextTick, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from '@/router'
import { useToolbarItems } from '@/composables/toolbar-items'
import { Dropdown } from 'bootstrap'

// The Export button of a service with the entries that the view of the service registered
// (see `useToolbarItem`). It opens at once for a link of the demo (`?demo=bruno`).
const route = useRoute()
const toolbar = useToolbarItems()
const exportButton = useTemplateRef('export-button')
const highlightItem = ref<string | null>(null)

watch(() => [route.query.demo, exportButton.value], async ([kind]) => {
    if (kind !== 'bruno' || !exportButton.value) {
        return
    }
    await nextTick()
    Dropdown.getOrCreateInstance(exportButton.value).show()
    highlightItem.value = 'Bruno collection'
}, { immediate: true })
</script>

<template>
    <div class="dropdown" v-if="toolbar.items.length > 0">
        <button
            type="button"
            class="btn btn-outline-secondary btn-compact dropdown-toggle"
            data-bs-toggle="dropdown"
            aria-expanded="false"
            ref="export-button"
        >
            <i class="bi bi-box-arrow-up me-1" aria-hidden="true"></i>Export
        </button>
        <ul class="dropdown-menu dropdown-menu-end export-menu">
            <li v-for="item in toolbar.items" :key="item.id">
                <button class="dropdown-item" @click.prevent="highlightItem = null; item.onClick()" :class="{ 'menu-highlight': highlightItem == item.label}">
                    <i v-if="item.icon" :class="['bi', item.icon, 'me-2']" aria-hidden="true"></i>{{ item.label }}
                </button>
            </li>
        </ul>
    </div>
</template>

<style scoped>
/* the height of the button and nothing more: in a line box the button would add the space of the baseline */
.dropdown {
    display: flex;
}
/* same look as the "Add filter" menu (.filter-menu in dashboard.css) */
.export-menu {
    --bs-dropdown-font-size: .8125rem;
    --bs-dropdown-min-width: 12rem;
    --bs-dropdown-padding-y: .25rem;
    --bs-dropdown-border-color: var(--layout-border);
    --bs-dropdown-border-radius: 6px;
    --bs-dropdown-bg: var(--layout-popover-background);
    --bs-dropdown-box-shadow: var(--layout-popover-shadow);
    --bs-dropdown-color: var(--layout-text);
    --bs-dropdown-link-color: var(--layout-text);
    --bs-dropdown-link-hover-color: var(--layout-text);
    --bs-dropdown-link-hover-bg: var(--layout-hover-background);
    --bs-dropdown-link-active-color: var(--layout-text);
    --bs-dropdown-link-active-bg: var(--layout-hover-background);
    --bs-dropdown-item-padding-y: .3rem;
    --bs-dropdown-item-padding-x: .75rem;
}
.export-menu .dropdown-item:focus-visible {
    outline: 2px solid var(--layout-accent);
    outline-offset: -2px;
}
.menu-highlight {
  background: var(--bs-primary-bg-subtle);
  animation: menu-pulse 1.6s ease-in-out 3;
}
@keyframes menu-pulse {
  30% { background: var(--bs-primary-border-subtle); }
}
@media (prefers-reduced-motion: reduce) {
  .menu-highlight { animation: none; }
}
</style>
