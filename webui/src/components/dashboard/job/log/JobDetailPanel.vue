<script setup lang="ts">
import { computed } from 'vue'
import LogDetailPanel from '../../log/LogDetailPanel.vue'
import RunContent from '../blocks/RunContent.vue'
import { getRouteName } from '@/composables/dashboard'
import type { Neighbour, Neighbours } from '@/composables/log-selection'
import { useRequestEvent } from '@/composables/request-event'

const props = defineProps<{
    eventId: string
    neighbours?: Neighbours
    // the text of the button that leads back to the job or the runs, shown where the panel covers the log
    back?: string
    backNarrowOnly?: boolean
}>()
defineEmits<{ close: [], neighbour: [direction: Neighbour] }>()

// the event holds the whole run, so there is nothing else to load
const { event, data, state, retry } = useRequestEvent<JobExecution>(() => props.eventId)
const fullView = computed(() => ({ name: getRouteName('job').value, params: { id: props.eventId } }))
</script>

<template>
    <log-detail-panel label="Job details" :full-view="fullView"
        :state="state" subject="Run" :has-data="!!event"
        :neighbours="neighbours" :back="back" :back-narrow-only="backNarrowOnly" @neighbour="direction => $emit('neighbour', direction)"
        @retry="retry" @close="$emit('close')">
        <run-content v-if="event && data" :event="event" :data="data" />
    </log-detail-panel>
</template>
