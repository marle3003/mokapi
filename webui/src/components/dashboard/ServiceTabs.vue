<script setup lang="ts">
import { nextTick, useId, useTemplateRef } from 'vue'
import type { RouteLocationNamedRaw } from 'vue-router'
import { isTabKey, panelElementId, scrollTowards, tabElementId, tabFadeWidth, useServiceTabs, useTabRow, type ServiceTab } from '@/composables/service-tabs'

// The tabs of a service view. The content of the selected tab comes as the slot named like the tab,
// only that one is rendered: the logs among them load while they are mounted.
const props = defineProps<{
    tabs: ServiceTab[]
    // the parameter of the selected row of the log in the view, see `useServiceTabs`. A view without a log has none.
    selectionKey?: string
    // the name of the region of the tabs and their content: "Topic Data" in the view of a topic
    label?: string
    // the tab the address of the view stands for, if the hash can't say it (the list of an entry), see `activeTabId`
    active?: string
    // the route of the service while the address is the one of an entry: a tab then leads there, see `useServiceTabs`
    serviceRoute?: RouteLocationNamedRaw
}>()

// a click on a tab, also on the one that is open: the view may show something else there (the overview of the service)
const emit = defineEmits<{ select: [id: string] }>()

const { activeId, select, selectByKey } = useServiceTabs(() => props.tabs, props.selectionKey, () => props.active, () => props.serviceRoute)

// the view of a topic has two rows with a tab of the same name, so the ids belong to the row
const row = useId()
const list = useTemplateRef<HTMLElement>('list')
const { cut, update } = useTabRow(list, () => activeId.value)

function scrollRow(edge: 'start' | 'end') {
    list.value!.scrollLeft = scrollTowards(list.value!, edge)
}

async function onKeydown(event: KeyboardEvent) {
    if (!isTabKey(event.key)) {
        return
    }
    event.preventDefault()
    const id = await selectByKey(event.key)
    await nextTick()
    if (id !== undefined) {
        document.getElementById(tabElementId(row, id))?.focus()
    }
}
</script>

<template>
    <section class="service-tabs" :aria-label="label ?? 'Service Data'">
        <div class="service-tab-row" :style="{ '--tab-fade': `${tabFadeWidth}px` }">
            <div ref="list" class="service-tab-list" :class="{ 'cut-start': cut.start, 'cut-end': cut.end }"
                role="tablist" @keydown="onKeydown" @scroll.passive="update">
                <button v-for="tab in tabs" :key="tab.id" type="button" role="tab"
                    :id="tabElementId(row, tab.id)" :class="{ active: tab.id === activeId }"
                    :aria-selected="tab.id === activeId" :aria-controls="panelElementId(row, tab.id)"
                    :tabindex="tab.id === activeId ? 0 : -1" @click="emit('select', tab.id); select(tab.id)">
                    {{ tab.label }}<small v-if="tab.count !== undefined">{{ ` ${tab.count}` }}</small>
                </button>
            </div>
            <!-- The fade alone doesn't tell: a tab can end just before the edge. The arrows say it and scroll the row.
                 The arrow keys move through the tabs, so these are for the mouse and stay out of the tab order. -->
            <button v-if="cut.start" type="button" class="tab-more tab-more-start" tabindex="-1" aria-label="Show earlier tabs" @click="scrollRow('start')">
                <i class="bi bi-chevron-left" aria-hidden="true"></i>
            </button>
            <button v-if="cut.end" type="button" class="tab-more tab-more-end" tabindex="-1" aria-label="Show more tabs" @click="scrollRow('end')">
                <i class="bi bi-chevron-right" aria-hidden="true"></i>
            </button>
        </div>
        <div v-if="activeId" :id="panelElementId(row, activeId)" class="service-tab-pane" role="tabpanel" :aria-labelledby="tabElementId(row, activeId)">
            <slot :name="activeId" />
        </div>
    </section>
</template>

<style scoped>
/* One thin muted line, the accent only marks the selected tab. The line is a shadow of the list and
   the accent of the selected tab lies over it with its 2 px: a border of the list with a button that
   overlaps it would be cut off by the scroll area and leave 1 px of the accent. The heights are whole
   pixels, so that the lines are not painted between two rows of pixels. */
/* The row scrolls sideways, so a flex column would squeeze it (min-height of a scroll area is 0) when the content below is longer than the room. */
.service-tab-row {
    position: relative;
    flex: none;
    /* the room of the arrow at the edge: its icon and a little air */
    --tab-arrow: 1rem;
}
.service-tab-list {
    position: relative;
    display: flex;
    gap: .375rem;
    overflow-x: auto;
    box-shadow: inset 0 -1px 0 var(--layout-border);
    scrollbar-width: none;
}
@media (prefers-reduced-motion: no-preference) {
    .service-tab-list {
        scroll-behavior: smooth;
    }
}
.service-tab-list::-webkit-scrollbar {
    display: none;
}
/* The row that is cut off fades out at that edge, so it shows that there are more tabs. The label is gone
   before the arrow starts (--tab-arrow), otherwise the arrow lies over the rest of a cut label. */
.service-tab-list.cut-end {
    mask-image: linear-gradient(to right, #000 calc(100% - var(--tab-fade)), transparent calc(100% - var(--tab-arrow)));
}
.service-tab-list.cut-start {
    mask-image: linear-gradient(to right, transparent var(--tab-arrow), #000 var(--tab-fade));
}
.service-tab-list.cut-start.cut-end {
    mask-image: linear-gradient(to right, transparent var(--tab-arrow), #000 var(--tab-fade), #000 calc(100% - var(--tab-fade)), transparent calc(100% - var(--tab-arrow)));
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
.tab-more {
    position: absolute;
    top: 0;
    bottom: 2px;
    width: var(--tab-fade);
    display: flex;
    align-items: center;
    padding: 0;
    border: 0;
    background: none;
    color: var(--layout-text-muted);
    font-size: .7rem;
}
.tab-more:hover {
    color: var(--layout-text);
}
.tab-more-start {
    left: 0;
    justify-content: flex-start;
}
.tab-more-end {
    right: 0;
    justify-content: flex-end;
}
/* The tables in the pane answer to the width of the view, not of the window: where a docked panel
   takes room, the same columns go. See `@container view` in dashboard.css. */
.service-tab-pane {
    container: view / inline-size;
    padding-top: var(--service-tab-pane-gap, 1rem);
}
</style>
