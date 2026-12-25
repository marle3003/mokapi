<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { useRoute } from '@/router';
import { computed } from 'vue';
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import MqttMessages from './MqttMessages.vue'
import MqttRequests from './MqttRequests.vue'
import { useMqtt } from '@/composables/mqtt';
import { useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const { formatAddress, fromatVersion } = useMqtt();
const { dashboard } = useDashboard();

useBreadcrumb(() => route.params.clientId ? [{ text: route.params.clientId.toString() }] : [])

const serviceName = route.params.service!.toString();
const clientId = route.params.clientId!.toString();
const service = computed(() => {
  const result = dashboard.value.getService(serviceName, 'mqtt');
  if (!result.service.value) {
    return { service: null, isLoading: result.isLoading }
  }
  return { data: result.service.value as MqttService, isLoading: false }
})


const client = computed(() => {
  if (!service.value || !service.value.data) {
    return null;
  }
  for (const client of service.value.data.clients){
    if (client.clientId == clientId) {
      return client;
    }
  }
  return null;
})
</script>

<template>
  <div v-if="service.data && client">
    <detail-header kind="Client Id" :name="client.clientId" type="MQTT">
      <detail-fact label="Cluster">
        <router-link :to="{ name: getRouteName('mqttService').value, params: { service: service.data.name } }">
          {{ service.data.name }}
        </router-link>
      </detail-fact>
      <detail-fact label="Address">{{ formatAddress(client.address) }}</detail-fact>
      <detail-fact label="Broker">{{ formatAddress(client.brokerAddress) }}</detail-fact>
      <detail-fact label="Protocol Version">{{ fromatVersion(client.protocolVersion) }}</detail-fact>
    </detail-header>

    <mqtt-messages :service="service.data" :client-id="clientId" :hide-when-empty="true" />
    <mqtt-requests :service="service.data" :client-id="clientId" />
  </div>
  <detail-not-found v-if="!service.isLoading && !client" :subject="`MQTT client &quot;${clientId}&quot;`" />
</template>
