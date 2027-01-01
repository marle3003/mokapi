<script setup lang="ts">
import { computed, useId, useTemplateRef, watch, nextTick } from 'vue'
import type { Neighbour, Neighbours } from '@/composables/log-selection'
import { failedStatusTone, failureReason, failureTone, rowFailure } from '@/composables/event-failure'
import { chainEvents, formatTime, missingCauseNote, type TimelineChain, type TimelineRow } from '@/composables/timeline'
import { fullViewLocation } from '@/composables/use-timeline'
import LogReason from '../log/LogReason.vue'
import NeighbourButtons from '../log/NeighbourButtons.vue'
import ScriptName from '../ScriptName.vue'

// The right side of the Timeline: the whole chain, one row per event with its offset to the root, below Newer and
// Older and the head of the chain. The details of the selected event are below it (see `EventPanel`).
// A row selects its event, the title of a row is a link to the full view of the event.
const props = defineProps<{
    chain: TimelineChain
    // the event whose details are shown below the chain
    selectedId?: string
    neighbours: Neighbours
    // the script of an event by its file name
    scriptOf: (row: TimelineRow) => string | undefined
}>()

const emit = defineEmits<{
    select: [event: MouseEvent, id: string]
    link: [event: MouseEvent]
    neighbour: [direction: Neighbour]
}>()

// a view can have two chains
const idPrefix = useId()
const steps = useTemplateRef<HTMLElement>('steps')

const effects = computed(() => `${props.chain.effects.length} ${props.chain.effects.length === 1 ? 'effect' : 'effects'}`)
const facts = computed(() => [formatTime(props.chain.root.event.time), props.chain.root.service, props.chain.effects.length > 0 ? effects.value : undefined]
    .filter(Boolean).join(' · '))

const rows = computed(() => chainEvents(props.chain).map(row => {
    const failure = rowFailure(row.event)
    // the status stands in its own place: a failure only adds what it says beyond it
    const reason = failure && failureReason(failure, true)
    return {
        row,
        href: fullViewLocation(row.event),
        reason,
        tone: failure && failureTone(failure.status),
        statusTone: failedStatusTone(failure),
        // where it came from, also below a reason: the script is what the user looks for after a failure
        note: row.missingCause ? missingCauseNote : undefined,
        source: row.depth === 0 ? row.service : props.scriptOf(row),
    }
}))

// an event far down a long chain is in view, the chain scrolls on its own when it is long
watch(() => props.selectedId, async () => {
    await nextTick()
    steps.value?.querySelector('[aria-current="true"]')?.scrollIntoView?.({ block: 'nearest' })
}, { flush: 'post' })
</script>

<template>
    <div class="chain-view">
        <div class="log-detail-actions">
            <neighbour-buttons :neighbours="neighbours" @neighbour="emit('neighbour', $event)" />
        </div>

        <header class="chain-head">
            <div class="chain-facts">{{ facts }}</div>
            <h2 class="chain-title">{{ chain.root.title }}</h2>
        </header>

        <ol ref="steps" class="chain-steps" aria-label="Events of the chain">
            <li v-for="{ row, href, reason, tone, statusTone, note, source } in rows" :key="row.event.id" class="chain-step"
                :class="{ 'is-selected': row.event.id === selectedId }" :style="{ '--depth': row.depth }"
                @click="emit('select', $event, row.event.id)">
                <span class="chain-offset">{{ row.depth === 0 ? 'start' : row.offset }}</span>
                <span class="chain-dot" :class="tone" aria-hidden="true"></span>
                <div class="chain-main">
                    <span class="chain-line">
                        <i v-if="row.depth > 0" class="bi bi-arrow-return-right chain-cause" aria-hidden="true"></i>
                        <span class="badge bg-secondary">{{ row.label }}</span>
                        <router-link v-if="href" custom :to="href" v-slot="{ href: url }">
                            <a class="chain-name" :href="url" :title="row.title" :aria-current="row.event.id === selectedId ? 'true' : undefined"
                                :aria-describedby="reason ? `${idPrefix}-${row.event.id}` : undefined" @click="emit('link', $event)">{{ row.title }}</a>
                        </router-link>
                        <button v-else type="button" class="chain-name" :title="row.title" :aria-current="row.event.id === selectedId ? 'true' : undefined"
                            :aria-describedby="reason ? `${idPrefix}-${row.event.id}` : undefined">{{ row.title }}</button>
                    </span>
                    <log-reason v-if="reason" :id="`${idPrefix}-${row.event.id}`" :reason="reason" :tone="tone" />
                    <div v-if="note" class="log-detail">{{ note }}</div>
                    <div v-else-if="source" class="log-detail">
                        <script-name v-if="row.depth > 0" :name="source" />
                        <template v-else>{{ source }}</template>
                    </div>
                </div>
                <span class="chain-status" :class="statusTone">{{ row.status?.text }}</span>
            </li>
        </ol>
    </div>
</template>
