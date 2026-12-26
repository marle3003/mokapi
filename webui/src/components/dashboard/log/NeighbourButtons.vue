<script setup lang="ts">
import type { Neighbour, Neighbours } from '@/composables/log-selection'

// The buttons Newer and Older beside a selected entry. Several elements, they take their place in the row of actions of their parent.
defineProps<{
    // whether there is a newer and an older entry
    neighbours: Neighbours
}>()
const emit = defineEmits<{ neighbour: [direction: Neighbour] }>()

const stepButtons: { direction: Neighbour, text: string, title: string }[] = [
    { direction: 'newer', text: 'Newer', title: 'Newer (arrow up)' },
    { direction: 'older', text: 'Older', title: 'Older (arrow down)' },
]
</script>

<template>
    <!-- not `disabled`: the button keeps the keyboard focus at the end of the list -->
    <button v-for="step in stepButtons" :key="step.direction" type="button" class="btn btn-outline-secondary btn-compact"
        :class="{ disabled: !neighbours[step.direction] }" :aria-disabled="neighbours[step.direction] ? undefined : 'true'"
        :title="step.title" @click="neighbours[step.direction] && emit('neighbour', step.direction)">
        {{ step.text }}
    </button>
</template>
