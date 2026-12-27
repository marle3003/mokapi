<script setup lang="ts">
import DetailLoadNotice from '../DetailLoadNotice.vue'
import { useRoute } from '@/router'
import { useRequestEvent } from '@/composables/request-event'
import { useBreadcrumb } from '@/composables/breadcrumb'
import RunContent from './blocks/RunContent.vue'

// The full view of a run, with the same content as its panel.
const route = useRoute()
const { event, data, state, retry } = useRequestEvent<JobExecution>(() => route.params.id as string)
useBreadcrumb(() => event.value?.traits.name ? [{ text: event.value.traits.name }] : [])
</script>

<template>
    <detail-load-notice :state="state" subject="Run" :has-data="!!event" event @retry="retry" />
    <run-content v-if="event && data" :event="event" :data="data" />
</template>
