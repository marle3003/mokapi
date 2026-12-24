<script setup lang="ts">
import { failureTone } from '@/composables/event-failure'

// The status and the full reason of a failed event, on top of the details of any protocol.
defineProps<{ failure: EventFailure }>()
</script>

<template>
    <div class="problem-why" :class="failureTone(failure.status)">
        <strong>{{ failure.status }}</strong>
        <p v-if="failure.reason">{{ failure.reason }}</p>
    </div>
</template>
