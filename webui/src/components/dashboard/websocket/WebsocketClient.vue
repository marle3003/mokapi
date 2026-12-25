<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { useRoute } from '@/router';
import { computed } from 'vue';
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import WebsocketMessages from './WebsocketMessages.vue'
import WebsocketEvents from './WebsocketEvents.vue'
import { useWebsocket } from '@/composables/websocket';
import { useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const { dashboard } = useDashboard();
const { formatAddress } = useWebsocket();

useBreadcrumb(() => route.params.id ? [{ text: route.params.id.toString() }] : [])

const serviceName = route.params.service!.toString();
const clientId = route.params.id!.toString();
const service = computed(() => {
  const result = dashboard.value.getService(serviceName, 'websocket');
  if (!result.service.value) {
    return { service: null, isLoading: result.isLoading }
  }
  return { data: result.service.value as WebsocketService, isLoading: false }
})


const client = computed(() => {
  if (!service.value || !service.value.data || !service.value.data.clients) {
    return null;
  }
  for (const client of service.value.data.clients){
    if (client.id == clientId) {
      return client;
    }
  }
  return null;
})
</script>

<template>
  <div v-if="service.data && client">
    <detail-header kind="Client Address" :name="formatAddress(client.address)" type="WebSocket">
      <detail-fact label="Service">
        <router-link :to="{ name: getRouteName('websocketService').value, params: { service: service.data.name } }">
          {{ service.data.name }}
        </router-link>
      </detail-fact>
      <detail-fact label="Server">{{ formatAddress(client.serverAddress) }}</detail-fact>
    </detail-header>

    <websocket-messages :service="service.data" :client-id="client.id" hide-when-empty />
    <websocket-events :service="service.data" :client-id="client.id" />
  </div>
  <detail-not-found v-if="!service.isLoading && !client" :subject="`Websocket client &quot;${clientId}&quot;`" />
</template>
