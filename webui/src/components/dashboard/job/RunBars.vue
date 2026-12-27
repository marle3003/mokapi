<script setup lang="ts">
import type { RunBars } from '@/composables/job'

// The last runs of a job as bars, the newest on the right. Height and color say how a run ended, a click opens the run.
// The bars are a shortcut for the mouse: for screen readers they are one image, and the rows of the log lead to the same runs
// with the keyboard.
defineProps<{ runBars: RunBars }>()
defineEmits<{ open: [id: string] }>()
</script>

<template>
    <div class="run-bars">
        <div class="run-bars-image" role="img" :aria-label="runBars.label">
            <span v-for="bar in runBars.bars" :key="bar.id" class="run-bar" :class="`run-bar-${bar.height}`" :title="bar.tooltip"
                @click="$emit('open', bar.id)"></span>
        </div>
        <p class="run-bars-note">{{ runBars.note }}</p>
    </div>
</template>
