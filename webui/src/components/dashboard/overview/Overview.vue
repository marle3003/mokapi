<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { useOverview } from '@/composables/use-overview'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import type { AppInfo } from '@/types/dashboard'
import Loading from '@/components/Loading.vue'
import DockedPanel from '../DockedPanel.vue'
import OverviewHeading from './OverviewHeading.vue'
import OverviewTiles from './OverviewTiles.vue'
import ProblemDetailPanel from './ProblemDetailPanel.vue'
import ProblemsTable from './ProblemsTable.vue'

const props = defineProps<{ appInfo: AppInfo }>()

const table = useTemplateRef('table')
const tableElement = computed<HTMLElement | null>(() => table.value?.$el ?? null)

const {
    state, loaded, loadFailure, heading, problems, rows, expanded, toggleExpanded, tiles, runtime, now, olderErrors,
    serviceCount, selectedEvent, selectedProblem, selectedId, select, onRowClick, onLinkClick,
} = useOverview(() => props.appInfo.activeServices ?? [], tableElement)

// Closing the panel removes the focused button: the focus goes back to the row. This runs before the
// DOM changes, so the row is still marked as selected.
watch(selectedId, id => {
    if (id === undefined && document.activeElement?.closest('.log-detail-panel')) {
        tableElement.value?.querySelector<HTMLElement>('[aria-selected="true"] a')?.focus({ preventScroll: true })
    }
})

useCoveringPanel(useTemplateRef<HTMLElement>('page'), selectedId)
</script>

<template>
    <div ref="page" class="overview-page">
        <div v-if="state === 'no-service'" class="overview-empty">
            <h2>No service available</h2>
            <p>Mokapi is running, but it hasn't loaded an API yet. Start it with a specification or a folder:</p>
            <pre><code>mokapi ./petstore.yaml</code></pre>
            <p>Did you already do that? <router-link :to="{ name: getRouteName('configs').value }">Configs</router-link> shows the files Mokapi has read.</p>
        </div>
        <template v-else>
            <overview-heading :state="state" :heading="heading" :runtime="runtime" />
            <!-- above everything whose height depends on the problems, so the tiles stay in place. Without all counters
                 they would claim that nothing arrived. -->
            <overview-tiles v-if="loaded" :tiles="tiles" :now="now" />

            <p v-if="loadFailure" class="overview-note" role="alert">The {{ loadFailure }} could not be loaded. Reload the page to try again.</p>
            <loading v-else-if="state === 'loading'" />
            <p v-else-if="state === 'waiting'" class="overview-note">
                {{ serviceCount === 1 ? '1 service is' : `${serviceCount} services are` }} ready. Requests, messages and jobs show up here as soon as they arrive.
            </p>
            <p v-else-if="state === 'none'" class="overview-note">
                Failed requests, invalid messages and job errors show up here with their reason.
                <template v-if="olderErrors">Older errors are no longer kept.</template>
            </p>

            <div v-if="state === 'problems' || (loaded && selectedId)" class="card-group">
                <div class="log-layout overview-layout">
                    <problems-table v-if="problems.length > 0" ref="table" :rows="rows" :total="problems.length" :expanded="expanded"
                        :selected-id="selectedId" :now="now"
                        @row-click="onRowClick" @link-click="onLinkClick" @toggle="toggleExpanded" />
                    <docked-panel>
                        <problem-detail-panel v-if="selectedId" :event="selectedEvent" :problem="selectedProblem" :now="now"
                            back="Problems" @close="select(undefined)" @select="select" />
                    </docked-panel>
                </div>
            </div>
        </template>
    </div>
</template>
