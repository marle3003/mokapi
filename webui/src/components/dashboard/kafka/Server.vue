<script setup lang="ts">
import Loading from '@/components/Loading.vue';
import ServerView from '../asyncapi/ServerView.vue';
import DetailNotFound from '../DetailNotFound.vue';
import { getRouteName } from '@/composables/dashboard';
import { useAsyncApiServer } from '@/composables/asyncapi-server';
import { usePrettyBytes } from '@/composables/usePrettyBytes';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { computed } from 'vue';

const { serviceName, server, isLoading } = useAsyncApiServer<KafkaService>('kafka')
const { format: formatBytes } = usePrettyBytes();
const { duration } = usePrettyDates();

function formatValue(value: unknown, key: string) {
  switch (key) {
    case 'log.segment.bytes':
    case 'log.retention.bytes':
        return formatBytes(value);
    case 'log.retention':
    case 'log.retention.check.interval.ms':
    case 'log.segment.delete.delay.ms':
    case 'log.roll':
    case 'group.initial.rebalance.delay.ms':
    case 'group.min.session.timeout.ms':
        return duration(value as number);
    default: 
        return value;
  }
}

const bindings = computed<[string, unknown][]>(() =>
  Object.entries(server.value?.configs ?? {}).map(([key, value]) => [key, formatValue(value, key)]))
</script>

<template>
    <server-view v-if="server" :server="server" type="Kafka" service-label="Cluster" :service-name="serviceName!"
        :service-route="{ name: getRouteName('kafkaService').value, params: { service: serviceName } }" :bindings="bindings" />
    <loading v-if="isLoading"></loading>
    <detail-not-found v-if="!server && !isLoading" subject="Kafka server" />
</template>
