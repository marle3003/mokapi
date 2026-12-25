<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import MqttTopics from './MqttTopics.vue'
import MqttMessages from './MqttMessages.vue'
import MqttTopic from './MqttTopic.vue'
import Servers from './Servers.vue'
import Server from './Server.vue'
import Configs from '../Configs.vue'
import MqttClients from './MqttClients.vue'
import MqttClient from './MqttClient.vue'
import Message from './Message.vue'
import Request from './MqttRequest.vue'
import { getRouteName } from '@/composables/dashboard';
import '@/assets/mqtt.css'
import ExportAsyncApi from './export/AsyncAPI.vue'
import { useToolbarItem } from '@/composables/toolbar-items.ts'
import Breadcrumb from '../Breadcrumb.vue'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { useService } from '@/composables/service.ts'
import type { ServiceTab } from '@/composables/service-tabs'

const { service, serviceName, loadState, retry, onServicePage } = useService<MqttService>('mqtt')

const route = useRoute();
const exportAsyncAPIDialogVisible = ref(false)

const tabs = computed<ServiceTab[]>(() => [
    { id: 'topics', label: 'Topics', count: service.value?.topics?.length ?? 0 },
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
    }
)

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('mqtt', service.value?.name, route), ...tail.value])
</script>

<template>
    <Breadcrumb :items="breadcrumb" />

    <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <div v-if="$route.name == getRouteName('mqttService').value && service != null">
        <service-info-card :service="service" type="MQTT" />

        <service-tabs :tabs="tabs" selection-key="message">
            <template #topics>
                <mqtt-topics :service="service" />
            </template>
            <template #messages>
                <div class="d-flex justify-content-end mb-2">
                    <router-link :to="{ name: getRouteName('mqttServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                        Open as tab
                    </router-link>
                </div>
                <div class="card-group">
                    <mqtt-messages :service="service" />
                </div>
            </template>
            <template #servers>
                <servers :service-name="service.name" :servers="service.servers" />
            </template>
            <template #clients>
                <mqtt-clients :service="service" />
            </template>
            <template #configs>
                <configs :configs="service.configs" />
            </template>
        </service-tabs>
    </div>
    <div class="card-group" v-if="$route.name == getRouteName('mqttServiceLog').value && service != null">
        <mqtt-messages :service="service" />
    </div>
    <div v-if="$route.matched.some(route => route.name === getRouteName('mqttTopic').value)">
        <mqtt-topic :service="service"></mqtt-topic>
    </div>
    <div v-if="$route.name == getRouteName('mqttClient').value">
        <mqtt-client></mqtt-client>
    </div>
    <div v-if="$route.name == getRouteName('mqttServer').value">
        <server></server>
    </div>
    <message v-if="$route.name == getRouteName('mqttMessage').value"></message>
    <request v-if="$route.name == getRouteName('mqttRequest').value"></request>
    <ExportAsyncApi v-if="service" :service-name="service.name" v-model:visible="exportAsyncAPIDialogVisible" />
</template>
