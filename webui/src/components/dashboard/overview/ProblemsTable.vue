<script setup lang="ts">
import { nextTick, onBeforeUpdate, onUpdated, useTemplateRef, watch } from 'vue'
import { getRouteName } from '@/composables/dashboard'
import { formatAgo, visibleProblems } from '@/composables/overview'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { fullViewLocation } from '@/composables/use-timeline'
import type { ProblemRow } from '@/composables/use-overview'
import ProblemBadge from './ProblemBadge.vue'

const props = defineProps<{
    rows: ProblemRow[]
    // the number of problems, also those that are not shown
    total: number
    expanded: boolean
    selectedId?: string
    now: number
}>()
const { format } = usePrettyDates()
defineEmits<{
    rowClick: [event: MouseEvent, id: string]
    linkClick: [event: MouseEvent]
    toggle: []
}>()

// The title links to the full view. An event without one (a rejected mail) links to the overview
// with its panel, which a new tab can open as well.
function linkOf(row: ProblemRow) {
    const event = row.problem.events.find(e => e.id === row.eventId)!
    return fullViewLocation(event) ?? { name: getRouteName('dashboard').value, query: { event: event.id } }
}

const body = useTemplateRef<HTMLElement>('body')

// A live update can move a row, which takes the focus away from its link.
let focused: HTMLElement | undefined
onBeforeUpdate(() => {
    const element = document.activeElement as HTMLElement
    focused = body.value?.contains(element) ? element : undefined
})
onUpdated(() => {
    if (focused?.isConnected && document.activeElement === document.body) {
        focused.focus({ preventScroll: true })
    }
})

// with the arrow keys the focus follows the selection, if it is in the table
watch(() => props.selectedId, async () => {
    if (body.value?.contains(document.activeElement)) {
        await nextTick()
        body.value.querySelector<HTMLElement>('[aria-selected="true"] a')?.focus({ preventScroll: true })
    }
})
</script>

<template>
    <section class="card" aria-label="Problems">
        <div class="card-body">
            <table class="table dataTable selectable overview-problems" aria-label="Problems">
                <thead>
                    <tr>
                        <th scope="col" class="text-left">What failed and why</th>
                        <th v-if="!selectedId" scope="col" class="text-left problem-service">Service</th>
                        <th scope="col" class="text-end problem-times">Times</th>
                        <th scope="col" class="text-end problem-last">Last</th>
                    </tr>
                </thead>
                <tbody ref="body">
                    <tr v-for="(row, index) in rows" :key="row.problem.key" :data-event-id="row.eventId"
                        :aria-selected="row.eventId === selectedId ? 'true' : undefined"
                        @click="$emit('rowClick', $event, row.eventId)">
                        <td>
                            <router-link custom :to="linkOf(row)" v-slot="{ href }">
                                <a class="problem-title" :href="href" :aria-describedby="`problem-failure-${index}`"
                                    @click="$emit('linkClick', $event)">
                                    <problem-badge :problem="row.problem" />
                                    <span class="problem-name" :title="row.problem.title">{{ row.problem.title }}</span>
                                </a>
                            </router-link>
                            <div :id="`problem-failure-${index}`" class="problem-failure">
                                <span class="problem-status" :class="row.problem.tone">{{ row.problem.status }}</span>
                                {{ row.problem.reason }}
                            </div>
                        </td>
                        <td v-if="!selectedId" class="problem-service" :title="row.problem.service">{{ row.problem.service }}</td>
                        <td class="text-end">{{ row.problem.events.length }}</td>
                        <td class="text-end" :title="format(row.problem.events[0].time)">{{ formatAgo(row.problem.events[0].time, now) }}</td>
                    </tr>
                </tbody>
            </table>
            <button v-if="total > visibleProblems" type="button" class="btn btn-link overview-more" :aria-expanded="expanded" @click="$emit('toggle')">
                {{ expanded ? `Show the latest ${visibleProblems}` : `Show all ${total} problems` }}
            </button>
        </div>
    </section>
</template>
