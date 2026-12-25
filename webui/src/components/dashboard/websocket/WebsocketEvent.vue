<script setup lang="ts">
import Loading from '@/components/Loading.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailNotFound from '../DetailNotFound.vue'
import DetailSection from '../DetailSection.vue'
import { useRoute } from '@/router'
import { computed } from 'vue'
import { useRequestEvent } from '@/composables/request-event'
import Actions from '../Actions.vue'
import EventSummary from './event/EventSummary.vue'
import EventDetails from './event/EventDetails.vue'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const props = defineProps<{
    service: WebsocketService,
}>()

const route = useRoute()
const { event, data, isLoading } = useRequestEvent<WebsocketConnectionLog>(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('websocket', event.value.traits, route, 'Event') : [])
const hasActions = computed(() => (data.value?.actions?.length ?? 0) > 0)
</script>

<template>
    <div v-if="event && data">
        <detail-header>
            <event-summary :event="event" :data="data" />
            <event-details :event="event" :data="data" :service="props.service" />
        </detail-header>

        <detail-section v-if="hasActions" title="Event Handlers">
            <actions :actions="data.actions" />
        </detail-section>
    </div>
    <loading v-if="!event && isLoading"></loading>
    <detail-not-found v-if="!event && !isLoading" subject="WebSocket Event" event />
</template>
