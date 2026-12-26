<script setup lang="ts">
import type { ServiceLoadState } from '@/composables/service'
import Loading from '@/components/Loading.vue'
import DetailNotFound from './DetailNotFound.vue'
import ServiceLoadNotice from './ServiceLoadNotice.vue'

// What a full view of an event says above its content while the event is not (or not fully) there: loading,
// not found or failed. A ready event shows nothing.
defineProps<{
    state: ServiceLoadState
    // what the event is, e.g. "Kafka message"
    subject: string
    // a failed reload keeps the event on screen, the notice then sits above it
    hasData?: boolean
    // the subject is an event: not found says that Mokapi keeps only the latest ones
    event?: boolean
}>()

defineEmits<{ retry: [] }>()
</script>

<template>
    <loading v-if="state.status === 'loading'" />
    <detail-not-found v-else-if="state.status === 'notFound'" :subject="subject" :event="event" />
    <service-load-notice v-else-if="state.status === 'failed'" :state="state" :subject="subject" :has-service="hasData"
        @retry="$emit('retry')" />
</template>
