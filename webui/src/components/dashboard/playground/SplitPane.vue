<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { shareAfterKey, shareAtPointer, splitLimits, useSplitShare } from '@/composables/split-pane'

// The script on the left, its output on the right, both down to the bottom of the room they get. The border between them can be moved
// with the mouse and the arrow keys. With room for one side only (`single`, below 760 px) a switch shows the script or the output;
// both stay mounted, so the editor keeps its state and the output its scroll position.
const pane = defineModel<'script' | 'output'>('pane', { default: 'script' })
defineProps<{
    single: boolean
    // the entries and the errors of the output, shown beside its name in the switch
    outputCount: number
    outputErrors: number
}>()

const sides = useTemplateRef<HTMLElement>('sides')
const { share, set } = useSplitShare()

function onKeydown(e: KeyboardEvent) {
    const next = shareAfterKey(share.value, e.key)
    if (next !== undefined) {
        e.preventDefault()
        set(next)
    }
}

// The pointer stays with the border while it is pressed, also when it leaves it or the window.
function onPointerdown(e: PointerEvent) {
    const border = e.currentTarget as HTMLElement
    border.setPointerCapture(e.pointerId)
}

function onPointermove(e: PointerEvent) {
    if ((e.currentTarget as HTMLElement).hasPointerCapture(e.pointerId)) {
        set(shareAtPointer(e.clientX, sides.value!.getBoundingClientRect()))
    }
}
</script>

<template>
    <div class="split-pane">
        <div v-if="single" class="split-pane-switch">
            <div class="btn-group" role="group" aria-label="Show">
                <button type="button" class="btn btn-outline-secondary btn-compact" :class="{ active: pane === 'script' }"
                    :aria-pressed="pane === 'script'" @click="pane = 'script'">Script</button>
                <button type="button" class="btn btn-outline-secondary btn-compact" :class="{ active: pane === 'output' }"
                    :aria-pressed="pane === 'output'" @click="pane = 'output'">Output <span v-if="outputCount" class="split-pane-count">{{ outputCount }}</span></button>
            </div>
            <span v-if="outputErrors" class="split-pane-errors">{{ outputErrors }} {{ outputErrors === 1 ? 'error' : 'errors' }}</span>
        </div>
        <div ref="sides" class="split-pane-sides">
            <div v-show="!single || pane === 'script'" class="split-pane-side split-pane-script">
                <slot name="script" />
            </div>
            <div v-if="!single" class="split-pane-border" role="separator" tabindex="0" aria-orientation="vertical" aria-label="Width of the output"
                :aria-valuenow="Math.round(share)" :aria-valuemin="splitLimits.min" :aria-valuemax="splitLimits.max"
                @keydown="onKeydown" @pointerdown="onPointerdown" @pointermove="onPointermove"></div>
            <div v-show="!single || pane === 'output'" class="split-pane-side split-pane-output" :style="single ? undefined : { flexBasis: `${share}%` }">
                <slot name="output" />
            </div>
        </div>
    </div>
</template>
