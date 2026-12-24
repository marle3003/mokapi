<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { directionTitle } from '@/composables/websocket'

defineProps<{
    event: ServiceEvent
    data: WebsocketMessageData
    // in the detail panel of the log: a badge tells the direction, the full view has the Service Type
    inPanel?: boolean
}>()

const { format } = usePrettyDates()
</script>

<template>
    <div class="row">
        <div class="col">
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
            <span class="badge bg-secondary" aria-label="Service Type">Websocket</span>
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
