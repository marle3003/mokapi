<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { useRoute } from '@/router';
import { computed } from 'vue';
import Message from '../../Message.vue';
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
      <div class="card-group">
        <section class="card" aria-label="Info">
            <div class="card-body">
                <div class="row">
                    <div class="col-8 header mb-3">
                        <p id="address" class="label">Client Address</p>
                        <p aria-labelledby="address">
                          {{ formatAddress(client.address) }}
                        </p>
                    </div>
                    <div class="col">
                        <p id="service" class="label">Service</p>
                        <p>
                          <router-link :to="{
                              name: getRouteName('websocketService').value,
                              params: {service: service.data?.name},
                          }" aria-labelledby="service">
                          {{ service.data?.name }}
                        </router-link>
                        </p>
                    </div>
                    <div class="col text-end">
                        <span class="badge bg-secondary api" title="Type of API" aria-label="Type of API">Websocket</span>
                    </div>
                </div>
                <div class="row">
                  <div class="col-sm-2 col-4">
                    <p id="server" class="label">Server</p>
                    <p aria-labelledby="server">{{ formatAddress(client.serverAddress) }}</p>
                  </div>
                </div>
            </div>
          </section>
      </div>
      <div class="card-group">
        <websocket-messages :service="service.data" :client-id="client.id" hide-when-empty />
      </div>
      <div class="card-group">
        <websocket-events :service="service.data" :client-id="client.id" />
      </div>
  </div>
  <div v-if="!service.isLoading && !client">
    <Message :message="`Websocket client ${clientId} not found`"></Message>
  </div>
</template>