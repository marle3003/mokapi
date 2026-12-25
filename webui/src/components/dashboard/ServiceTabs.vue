<script setup lang="ts">
import { onMounted } from 'vue'
import { focusPendingTab, isTabKey, panelElementId, tabElementId, useServiceTabs, type ServiceTab } from '@/composables/service-tabs'

// The tabs of a service view. The content of the selected tab comes as the slot named like the tab,
// only that one is rendered: the logs among them load while they are mounted.
const props = defineProps<{
    tabs: ServiceTab[]
    // the parameter of the selected row of the log in the view, see `useServiceTabs`
    selectionKey: string
    // the name of the region of the tabs and their content: "Topic Data" in the view of a topic
    label?: string
}>()

const { activeId, select, selectByKey } = useServiceTabs(() => props.tabs, props.selectionKey)

function onKeydown(event: KeyboardEvent) {
    if (isTabKey(event.key)) {
        event.preventDefault()
        void selectByKey(event.key)
    }
}

// the view is mounted again for a new hash, see `focusPendingTab`
onMounted(focusPendingTab)
</script>

<template>
    <section :aria-label="label ?? 'Service Data'">
        <div class="service-tab-list" role="tablist" @keydown="onKeydown">
            <button v-for="tab in tabs" :key="tab.id" type="button" role="tab"
                :id="tabElementId(tab.id)" :class="{ active: tab.id === activeId }"
                :aria-selected="tab.id === activeId" :aria-controls="panelElementId(tab.id)"
                :tabindex="tab.id === activeId ? 0 : -1" @click="select(tab.id)">
                {{ tab.label }}<small v-if="tab.count !== undefined">{{ ` ${tab.count}` }}</small>
            </button>
        </div>
        <div v-if="activeId" :id="panelElementId(activeId)" class="service-tab-pane" role="tabpanel" :aria-labelledby="tabElementId(activeId)">
            <slot :name="activeId" />
        </div>
    </section>
</template>

<style scoped>
/* One thin muted line, the accent only marks the selected tab. The line is a shadow of the list and
   the accent of the selected tab lies over it with its 2 px: a border of the list with a button that
   overlaps it would be cut off by the scroll area and leave 1 px of the accent. The heights are whole
   pixels, so that the lines are not painted between two rows of pixels. */
.service-tab-list {
    display: flex;
    gap: .375rem;
    overflow-x: auto;
    box-shadow: inset 0 -1px 0 var(--layout-border);
    scrollbar-width: none;
}
.service-tab-list::-webkit-scrollbar {
    display: none;
}
.service-tab-list button {
    padding: 4px .5rem 8px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: none;
    color: var(--layout-text-muted);
    font-size: .9rem;
    line-height: 20px;
    white-space: nowrap;
}
.service-tab-list button:hover {
    color: var(--layout-text);
}
.service-tab-list button.active {
    color: var(--layout-text);
    font-weight: 600;
    border-bottom-color: var(--layout-accent);
}
.service-tab-list button:focus-visible {
    outline: 2px solid var(--layout-accent);
    outline-offset: -2px;
}
.service-tab-list small {
    color: var(--layout-text-subtle);
    font-size: .7rem;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
}
/* The tables in the pane answer to the width of the view, not of the window: where a docked panel
   takes room, the same columns go. See `@container view` in dashboard.css. */
.service-tab-pane {
    container: view / inline-size;
    padding-top: 1rem;
}
</style>
