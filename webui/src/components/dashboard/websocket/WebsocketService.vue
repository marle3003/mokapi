<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import WebsocketChannels from './WebsocketChannels.vue'
import WebsocketMessages from './WebsocketMessages.vue'
import WebsocketChannel from './WebsocketChannel.vue'
import Servers from './Servers.vue'
import Server from './Server.vue'
import Configs from '../Configs.vue'
import WebsocketClients from './WebsocketClients.vue'
import WebsocketClient from './WebsocketClient.vue'
import WebsocketEvent from './WebsocketEvent.vue'
import Message from './Message.vue'
import { getRouteName } from '@/composables/dashboard';
import '@/assets/mqtt.css'
import ExportAsyncApi from './export/AsyncAPI.vue'
import ExportBruno from '../export/Bruno.vue'
import { useToolbarItem } from '@/composables/toolbar-items.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import Breadcrumb from '../Breadcrumb.vue'
import { useService } from '@/composables/service.ts'
import type { ServiceTab } from '@/composables/service-tabs'

const route = useRoute();
const { service, serviceName, loadState, retry, onServicePage } = useService<WebsocketService>('websocket')
const exportAsyncAPIDialogVisible = ref(false)
const exportBrunoDialogVisible = ref(false)
const tabs = computed<ServiceTab[]>(() => [
    { id: 'channels', label: 'Channels', count: service.value?.channels?.length ?? 0 },
    { id: 'messages', label: 'Messages' },
    { id: 'servers', label: 'Servers' },
    { id: 'clients', label: 'Clients' },
    { id: 'configs', label: 'Configs' },
])
useToolbarItem(
    {
        label: 'AsyncAPI specification',
        icon: 'bi-file-earmark-code',
        onClick: () => {
            exportAsyncAPIDialogVisible.value = true
        }
    },
    {
        label: 'Bruno collection',
        icon: 'bi-collection',
        onClick: () => {
            exportBrunoDialogVisible.value = true
        }
    }
)

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('websocket', service.value?.name, route), ...tail.value])
</script>

<template>
    <Breadcrumb :items="breadcrumb" />

    <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <div v-if="$route.name == getRouteName('websocketService').value && service != null">
        <service-info-card :service="service" type="Websocket" />

        <service-tabs :tabs="tabs" selection-key="message">
            <template #channels>
                <websocket-channels :service="service" />
            </template>
            <template #messages>
                <div class="d-flex justify-content-end mb-2">
                    <router-link :to="{ name: getRouteName('websocketServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                        Open as tab
                    </router-link>
                </div>
                <div class="card-group">
                    <websocket-messages :service="service" />
                </div>
            </template>
            <template #servers>
                <servers :service-name="service.name" :servers="service.servers" />
            </template>
            <template #clients>
                <websocket-clients :service="service" />
            </template>
            <template #configs>
                <configs :configs="service.configs" />
            </template>
        </service-tabs>
    </div>
    <div class="card-group" v-if="$route.name == getRouteName('websocketServiceLog').value && service != null">
        <websocket-messages :service="service" />
    </div>
    <div v-if="$route.matched.some(route => route.name === getRouteName('websocketChannel').value)">
        <websocket-channel v-if="service" :service="service"></websocket-channel>
    </div>
    <div v-if="$route.name == getRouteName('websocketClient').value">
        <websocket-client></websocket-client>
    </div>
    <div v-if="$route.name == getRouteName('websocketServer').value">
        <server></server>
    </div>
    <div v-if="$route.name == getRouteName('websocketEvent').value && service">
        <websocket-event :service="service"></websocket-event>
    </div>
    <message v-if="$route.name == getRouteName('websocketMessage').value"></message>
    <ExportAsyncApi v-if="service" :service-name="service.name" v-model:visible="exportAsyncAPIDialogVisible" />
    <ExportBruno v-if="service" type="websocket" :service-name="service.name" v-model:visible="exportBrunoDialogVisible" />
</template>
