<script setup lang="ts">
import TypeBadge from '../../TypeBadge.vue'
import { getRouteName } from '@/composables/dashboard'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { directionTitle } from '@/composables/websocket'

defineProps<{
    event: ServiceEvent
    data: WebsocketMessageData
    // in the detail panel of the log: a badge tells the direction, the full view has the type badge
    inPanel?: boolean
}>()

const { format } = usePrettyDates()
</script>

<template>
    <div class="row">
        <!-- the path names the full view, like the topic of a message of MQTT -->
        <div class="col" :class="{ 'col-8 header mb-3': !inPanel }">
            <p id="message-channel" class="label">Path</p>
            <p>
                <router-link
                    :to="{ name: getRouteName('websocketChannel').value, params: { service: event.traits.name, channel: event.traits.channel } }"
                    aria-labelledby="message-channel">
                    {{ data.channel }}
                </router-link>
            </p>
        </div>
        <div v-if="!inPanel" class="col text-end">
            <type-badge type="WebSocket" />
        </div>
    </div>
    <div class="row mb-2">
        <div class="col">
            <p id="message-time" class="label">Time</p>
            <p aria-labelledby="message-time">{{ format(event.time) }}</p>
        </div>
        <div v-if="inPanel" class="col text-end">
            <span class="badge bg-secondary" aria-label="Direction" :title="directionTitle(data.direction)">{{ data.direction }}</span>
        </div>
    </div>
</template>
