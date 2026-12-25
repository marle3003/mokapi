<script setup lang="ts">
// The protocol of a view: "Kafka", "MQTT", "WebSocket". The same badge in the header of a service, of a
// detail view and of a message, so that the protocols look alike everywhere.
defineProps<{
    type: string
}>()
</script>

<template>
    <span class="badge bg-secondary api" title="Type of API" aria-label="Type of API">{{ type }}</span>
</template>
