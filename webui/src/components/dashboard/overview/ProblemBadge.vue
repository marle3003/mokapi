<script setup lang="ts">
import type { Problem } from '@/composables/overview'

// The method of an HTTP request, the protocol of everything else. An outgoing request keeps its
// protocol label (`HTTP→`), which tells it from an incoming one.
defineProps<{ problem: Problem }>()
</script>

<template>
    <span v-if="!problem.method || problem.label !== 'HTTP'" class="badge bg-secondary">{{ problem.label }}</span>
    <span v-if="problem.method" class="badge operation" :class="problem.method.toLowerCase()">{{ problem.method }}</span>
</template>
