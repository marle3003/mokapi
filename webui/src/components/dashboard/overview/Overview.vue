<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useOverview } from '@/composables/use-overview'
import type { AppInfo } from '@/types/dashboard'
import Loading from '@/components/Loading.vue'
import OverviewHeading from './OverviewHeading.vue'
import OverviewTiles from './OverviewTiles.vue'
import ProblemDetailPanel from './ProblemDetailPanel.vue'
import ProblemsTable from './ProblemsTable.vue'

const props = defineProps<{ appInfo: AppInfo }>()

const table = useTemplateRef('table')
const panel = useTemplateRef<HTMLElement>('panel')
const tableElement = computed<HTMLElement | null>(() => table.value?.$el ?? null)

const {
    state, loadFailure, heading, problems, rows, expanded, toggleExpanded, tiles, runtime, now, olderErrors,
    serviceCount, selectedEvent, selectedProblem, selectedId, select, onRowClick, onLinkClick,
} = useOverview(() => props.appInfo.activeServices ?? [], tableElement)

// Closing the panel removes the focused button: the focus goes back to the row. This runs before the
// DOM changes, so the row is still marked as selected.
watch(selectedId, id => {
    if (id === undefined && panel.value?.contains(document.activeElement)) {
        tableElement.value?.querySelector<HTMLElement>('[aria-selected="true"] a')?.focus({ preventScroll: true })
    }
})

// Below the table the panel can open off screen, and then the click seems to do nothing. Only a
// click scrolls: arrow keys follow the rows, and a live update or a link must not move the page.
async function openRow(event: MouseEvent, id: string) {
    const selected = onRowClick(event, id)
    if (!selected) {
        return
    }
    await selected
    await nextTick()
    if (panel.value!.getBoundingClientRect().top >= tableElement.value!.getBoundingClientRect().bottom) {
        // without a behavior it jumps, which also suits prefers-reduced-motion
        panel.value!.scrollIntoView({ block: 'nearest' })
    }
}

const loaded = computed(() => state.value !== 'loading')
</script>

<template>
    <div class="overview-page">
        <div v-if="state === 'no-service'" class="overview-empty">
            <h2>No service available</h2>
            <p>Mokapi is running, but it hasn't loaded an API yet. Start it with a specification or a folder:</p>
            <pre><code>mokapi ./petstore.yaml</code></pre>
            <p>Did you already do that? <router-link :to="{ name: getRouteName('configs').value }">Configs</router-link> shows the files Mokapi has read.</p>
        </div>
        <template v-else>
            <overview-heading :state="state" :heading="heading" :runtime="runtime" />
            <!-- above everything whose height depends on the problems, so the tiles stay in place -->
            <overview-tiles v-if="loaded" :tiles="tiles" :now="now" />

            <p v-if="loadFailure" class="overview-note" role="alert">The {{ loadFailure }} could not be loaded. Reload the page to try again.</p>
            <loading v-else-if="!loaded" />
            <p v-else-if="state === 'waiting'" class="overview-note">
                {{ serviceCount === 1 ? '1 service is' : `${serviceCount} services are` }} ready. Requests, messages and jobs show up here as soon as they arrive.
            </p>
            <p v-else-if="state === 'none'" class="overview-note">
                Failed requests, invalid messages and job errors show up here with their reason.
                <template v-if="olderErrors">Older errors are no longer kept.</template>
            </p>

            <div v-if="loaded && (state === 'problems' || selectedId)" class="card-group">
                <div class="log-layout overview-layout">
                    <problems-table v-if="problems.length > 0" ref="table" :rows="rows" :total="problems.length" :expanded="expanded"
                        :selected-id="selectedId" :now="now"
                        @row-click="openRow" @link-click="onLinkClick" @toggle="toggleExpanded" />
                    <div v-if="selectedId" ref="panel" class="overview-panel">
                        <problem-detail-panel :event="selectedEvent" :problem="selectedProblem" :now="now"
                            @close="select(undefined)" @select="select" />
                    </div>
                </div>
            </div>
        </template>
    </div>
</template>
