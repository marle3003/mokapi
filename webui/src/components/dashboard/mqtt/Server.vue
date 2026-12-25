<script setup lang="ts">
import Loading from '@/components/Loading.vue';
import ServerView from '../asyncapi/ServerView.vue';
import DetailNotFound from '../DetailNotFound.vue';
import { getRouteName } from '@/composables/dashboard';
import { useAsyncApiServer } from '@/composables/asyncapi-server';
import { computed } from 'vue';
import { formatBindingValue, sortedEntries } from '@/composables/mqtt-bindings';

const { serviceName, server, isLoading } = useAsyncApiServer<MqttService>('mqtt')

const bindings = computed<[string, unknown][]>(() =>
  sortedEntries(server.value?.configs ?? {}).map(([key, value]) => [key, formatBindingValue(value)]))
</script>

<template>
    <server-view v-if="server" :server="server" type="MQTT" service-label="Cluster" :service-name="serviceName!"
        :service-route="{ name: getRouteName('mqttService').value, params: { service: serviceName } }" :bindings="bindings" />
    <loading v-if="isLoading"></loading>
    <detail-not-found v-if="!server && !isLoading" subject="MQTT server" />
</template>
