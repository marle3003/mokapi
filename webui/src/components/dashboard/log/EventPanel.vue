<script setup lang="ts">
import { computed } from 'vue'
import { useServiceByName } from '@/composables/service'
import { panelKind } from '@/composables/timeline'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import LogDetailPanel from './LogDetailPanel.vue'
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
//
// The Timeline and the search show it inside of their own view with the attribute `embedded`, which falls through to the shell of
// the panel (see `LogDetailPanel`): every panel has it as its only root node, and so has every other attribute, e.g. `hide-full-details`.
const props = defineProps<{ event?: ServiceEvent }>()

const kind = computed(() => props.event ? panelKind(props.event) : undefined)

// The panel of a WebSocket connection event needs the service for the channel and the client. Without it the details say
// what is missing.
const { service, loadState, retry } = useServiceByName<WebsocketService>(
    'websocket', () => kind.value === 'websocket-event' ? props.event?.traits.name : undefined)
</script>

<template>
    <log-detail-panel v-if="!event" label="Event details" :state="{ status: 'notFound' }" subject="Event" />
    <request-detail-panel v-else-if="kind === 'http'" :request-id="event.id" />
    <kafka-message-detail-panel v-else-if="kind === 'kafka-message'" :message-id="event.id" />
    <kafka-request-detail-panel v-else-if="kind === 'kafka-request'" :service="event.traits.name" :request-id="event.id" />
    <mqtt-message-detail-panel v-else-if="kind === 'mqtt-message'" :message-id="event.id" />
    <mqtt-request-detail-panel v-else-if="kind === 'mqtt-request'" :service="event.traits.name" :request-id="event.id" />
    <websocket-message-detail-panel v-else-if="kind === 'websocket-message'" :message-id="event.id" />
    <websocket-event-detail-panel v-else-if="kind === 'websocket-event' && service" :service="service" :event-id="event.id" />
    <service-load-notice v-else-if="kind === 'websocket-event'" :state="loadState" :service-name="event.traits.name"
        @retry="retry" />
    <ldap-request-detail-panel v-else-if="kind === 'ldap'" :request-id="event.id" />
    <mail-detail-panel v-else-if="kind === 'mail'" :event-id="event.id" />
    <job-detail-panel v-else-if="kind === 'job'" :event-id="event.id" />
</template>
