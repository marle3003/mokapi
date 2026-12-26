<script setup lang="ts">
import { reasonLine, type FailureReason, type Tone } from '@/composables/event-failure'

// The reason line of a failed entry, in the color of its failure. The whole text is its tooltip, the line may be cut off.
defineProps<{ reason: FailureReason, tone?: Tone }>()
</script>

<template>
    <div class="log-reason" :class="tone" :title="reasonLine(reason)">
        <b v-if="reason.prefix">{{ reason.prefix }}</b>{{ reason.prefix && reason.text ? ' ' : '' }}{{ reason.text }}
    </div>
</template>
