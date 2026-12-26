<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { panelKind } from '@/composables/timeline'
import LogDetailPanel from '../log/LogDetailPanel.vue'
import RequestDetailPanel from '../http/log/RequestDetailPanel.vue'
import KafkaMessageDetailPanel from '../kafka/log/KafkaMessageDetailPanel.vue'
import KafkaRequestDetailPanel from '../kafka/log/KafkaRequestDetailPanel.vue'
import MqttMessageDetailPanel from '../mqtt/log/MqttMessageDetailPanel.vue'
import MqttRequestDetailPanel from '../mqtt/log/MqttRequestDetailPanel.vue'
import WebsocketMessageDetailPanel from '../websocket/log/WebsocketMessageDetailPanel.vue'
import WebsocketEventDetailPanel from '../websocket/log/WebsocketEventDetailPanel.vue'
import LdapRequestDetailPanel from '../ldap/log/LdapRequestDetailPanel.vue'
import MailDetailPanel from '../mail/log/MailDetailPanel.vue'
import JobDetailPanel from '../job/log/JobDetailPanel.vue'

// The detail panel of the protocol the selected row belongs to. The event is missing when the row is
// not among the loaded events (a link to an event that is older than the window).
const props = defineProps<{
    event?: ServiceEvent
    // the text of the button that leads back to the timeline, shown where the panel covers the view
    back?: string
}>()
defineEmits<{ close: [] }>()

const kind = computed(() => props.event ? panelKind(props.event) : undefined)

// The panel of a WebSocket connection event needs the service for the channel and the client.
const { dashboard } = useDashboard()
const websocketService = shallowRef<ReturnType<typeof dashboard.value.getService>>()
watch(
    () => kind.value === 'websocket-event' ? props.event?.traits.name : undefined,
    (name, _, onCleanup) => {
        if (!name) {
            websocketService.value = undefined
            return
        }
        const res = dashboard.value.getService(name, 'websocket')
        websocketService.value = res
        onCleanup(() => res.close())
    },
    { immediate: true }
)
const service = computed(() => websocketService.value?.service.value as WebsocketService | null | undefined)
</script>

<template>
    <log-detail-panel v-if="!event" label="Event details" :state="{ status: 'notFound' }" subject="Event" :back="back" @close="$emit('close')" />
    <request-detail-panel v-else-if="kind === 'http'" :request-id="event.id" :back="back" @close="$emit('close')" />
    <kafka-message-detail-panel v-else-if="kind === 'kafka-message'" :message-id="event.id" :back="back" @close="$emit('close')" />
    <kafka-request-detail-panel v-else-if="kind === 'kafka-request'" :service="event.traits.name" :request-id="event.id" :back="back" @close="$emit('close')" />
    <mqtt-message-detail-panel v-else-if="kind === 'mqtt-message'" :message-id="event.id" :back="back" @close="$emit('close')" />
    <mqtt-request-detail-panel v-else-if="kind === 'mqtt-request'" :service="event.traits.name" :request-id="event.id" :back="back" @close="$emit('close')" />
    <websocket-message-detail-panel v-else-if="kind === 'websocket-message'" :message-id="event.id" :back="back" @close="$emit('close')" />
    <websocket-event-detail-panel v-else-if="kind === 'websocket-event' && service" :service="service" :event-id="event.id" :back="back" @close="$emit('close')" />
    <ldap-request-detail-panel v-else-if="kind === 'ldap'" :request-id="event.id" :back="back" @close="$emit('close')" />
    <mail-detail-panel v-else-if="kind === 'mail'" :event-id="event.id" :back="back" @close="$emit('close')" />
    <job-detail-panel v-else-if="kind === 'job'" :event-id="event.id" :back="back" @close="$emit('close')" />
</template>
