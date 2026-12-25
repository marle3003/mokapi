<script setup lang="ts">
import Loading from '@/components/Loading.vue';
import ServerView from '../asyncapi/ServerView.vue';
import DetailNotFound from '../DetailNotFound.vue';
import { getRouteName } from '@/composables/dashboard';
import { useAsyncApiServer } from '@/composables/asyncapi-server';
import { computed } from 'vue';

const { serviceName, server, isLoading } = useAsyncApiServer<WebsocketService>('websocket')

const bindings = computed<[string, unknown][]>(() => Object.entries(server.value?.configs ?? {}))
</script>

<template>
    <server-view v-if="server" :server="server" type="WebSocket" service-label="Service" :service-name="serviceName!"
        :service-route="{ name: getRouteName('websocketService').value, params: { service: serviceName } }" :bindings="bindings" />
    <loading v-if="isLoading"></loading>
    <detail-not-found v-if="!server && !isLoading" subject="WebSocket server" />
</template>
