<script setup lang="ts">
import ActivityBar from '@/components/dashboard/layout/ActivityBar.vue'
import Sidebar from '@/components/dashboard/layout/Sidebar.vue'
import TabBar from '@/components/dashboard/layout/TabBar.vue'
import DashboardViews from '@/components/dashboard/DashboardViews.vue'
import { viewKey } from '@/composables/dashboard-tabs'
import { useDashboardLayout } from '@/composables/dashboard-layout'
import { useNarrowWindow } from '@/composables/narrow-window'
import { useTabs } from '@/composables/use-tabs'
import type { AppInfo } from '@/types/dashboard'
import { useCoveringWidth } from '@/composables/covering-width'
import { panelSlotId, panelSlotKey } from '@/composables/panel-slot'
import { provide, useTemplateRef, type PropType } from 'vue'

defineProps({
    appInfo: { type: Object as PropType<AppInfo>, required: true },
})

const { isSidebarOpen } = useDashboardLayout()
const isNarrow = useNarrowWindow()
const { openInNewTab, dashboardPathOf } = useTabs()

// The detail panel of a log is at the right edge of the view, outside of its scroll area: it has its own
// scroll and, where there is too little room beside the view, it covers the whole view.
provide(panelSlotKey, `#${panelSlotId}`)
const covers = useCoveringWidth(useTemplateRef<HTMLElement>('body'))

// A plain click is a navigation like any other: the tabs follow the router. Ctrl/Cmd+click and a
// middle click would open a browser window or replace the active tab, so they open a tab instead.
// This applies to every link in the layout, also to those inside the views.
//
// Some list rows navigate with their own mouse handlers (`mouseup.left`, `mousedown.middle`) and
// not with the link in them. The rows of the request log don't: a plain click selects the row.
// The listener therefore also stops mousedown and mouseup of a new-tab
// click before they reach the row, and resolves the target from the link or, for the other cells,
// from the first dashboard link of the row.
const interactive = 'button, input, select, textarea, label'

function isNewTabClick(e: MouseEvent) {
    const isAuxiliary = e.type === 'mousedown' || e.type === 'mouseup' || e.type === 'auxclick'
    return (isAuxiliary && e.button === 1) || (e.type !== 'auxclick' && e.button === 0 && (e.ctrlKey || e.metaKey))
}

function targetPathOf(target: Element): string | undefined {
    const link = target.closest('a')
    // the tabs handle their own clicks: a middle click closes
    if (link?.closest('.tab-bar')) {
        return undefined
    }
    if (link) {
        return dashboardPathOf(link)
    }
    if (target.closest(interactive)) {
        return undefined
    }
    // a row whose first link is not its target (the HTTP paths start with the operation badges) marks the target
    const row = target.closest('tbody tr')
    const rowLink = row?.querySelector<HTMLAnchorElement>('a[data-row-target]') ?? row?.querySelector('a')
    return rowLink ? dashboardPathOf(rowLink) : undefined
}

function openInNewTabInstead(e: MouseEvent) {
    if (!isNewTabClick(e)) {
        return
    }
    const path = targetPathOf(e.target as Element)
    if (!path) {
        return
    }
    e.preventDefault()
    e.stopPropagation()
    if (e.type === 'click' || e.type === 'auxclick') {
        openInNewTab(path)
    }
}
</script>

<template>
    <div class="dashboard-layout-tabbed" @mousedown.capture="openInNewTabInstead" @mouseup.capture="openInNewTabInstead"
         @click.capture="openInNewTabInstead" @auxclick.capture="openInNewTabInstead">
        <activity-bar :app-info="appInfo" />
        <sidebar v-if="isSidebarOpen(isNarrow)" :app-info="appInfo" />
        <div class="dashboard-main">
            <tab-bar />
            <div ref="body" class="dashboard-body" :class="{ 'panel-covers': covers }">
                <div class="dashboard-view">
                    <dashboard-views :key="viewKey($route.fullPath)" :app-info="appInfo" />
                </div>
                <div :id="panelSlotId" class="dashboard-panel-slot"></div>
            </div>
        </div>
    </div>
</template>
