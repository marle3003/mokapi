<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { useTimeline } from '@/composables/use-timeline'
import { useCoveredList } from '@/composables/use-covering-panel'
import StateMessage from '../StateMessage.vue'
import TwoSides from '../TwoSides.vue'
import DetailSide from '../service/DetailSide.vue'
import LogRoleScope from '../service/LogRoleScope.vue'
import ChainList from './ChainList.vue'
import ChainView from './ChainView.vue'
import TimelineDetailPanel from './TimelineDetailPanel.vue'

// The Timeline: the chains on the left, the selected chain with the details of one of its events on the right, in the frame of
// a service (see `TwoSides`). Loading, no events and a failed load say so in the full width, there is no chain to show then.
// With a filter that has no match both sides stay: the chain that is open stays on the right.
const frame = useTemplateRef<InstanceType<typeof TwoSides>>('frame')
const list = useTemplateRef<InstanceType<typeof ChainList>>('list')
const timeline = useTimeline(computed(() => list.value?.table ?? null))
const {
    state, selectedId, selectedChain, selectedEvent, neighbours, scriptOf, close, onRowClick, onLinkClick, selectNeighbour, rootIdOf,
} = timeline

const split = computed(() => !['loading', 'failed', 'empty'].includes(state.value))
const selected = computed(() => selectedId.value !== undefined)

// With little room the chain replaces the list. Closing it leads back to the scroll position and the entry.
useCoveredList(computed(() => frame.value?.$el ?? null), selectedId, rootIdOf)

// another chain starts at its top
watch(() => selectedChain.value?.root.event.id, async () => {
    await nextTick()
    const scroller = frame.value?.$el.querySelector('.detail-scroll')
    if (scroller) {
        scroller.scrollTop = 0
    }
})
</script>

<template>
    <two-sides ref="frame" :split="split" :detail-wanted="selected" :keep-list="selected" list-label="Timeline">
        <template #list>
            <log-role-scope role="owner">
                <chain-list ref="list" :timeline="timeline" />
            </log-role-scope>
        </template>

        <template #detail="{ single }">
            <detail-side label="Chain" :back-label="single ? 'Timeline' : undefined" @back="close">
                <state-message v-if="!selected" title="Select an entry">
                    <p>Its chain is shown here: what started it, what your scripts did next, and what failed.</p>
                </state-message>
                <template v-else>
                    <chain-view v-if="selectedChain" :chain="selectedChain" :selected-id="selectedId" :neighbours="neighbours" :script-of="scriptOf"
                        @select="onRowClick" @link="onLinkClick" @neighbour="selectNeighbour" />
                    <timeline-detail-panel :event="selectedEvent" embedded />
                </template>
            </detail-side>
        </template>
    </two-sides>
</template>
