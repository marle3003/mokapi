<script setup lang="ts">
import StateMessage from './StateMessage.vue'
import { sitePath } from '@/composables/site-base'

// What a view below a service says when the topic, client, message ... of its address is gone.
defineProps<{
    // what is missing: "Kafka topic "orders""
    subject: string
    // an event: Mokapi keeps only the latest ones. Otherwise the object of the service may have been removed.
    event?: boolean
}>()
</script>

<template>
    <state-message :title="`${subject} not found`">
        <p v-if="event">
            Mokapi keeps only the latest events and loses them when it restarts.
            <a :href="sitePath('/docs/configuration/static/cli-flags#event-store-default-size')">Event store size</a>
        </p>
        <p v-else>It may have been removed or renamed.</p>
    </state-message>
</template>
