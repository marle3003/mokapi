<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import KafkaTopics from './KafkaTopics.vue'
import KafkaGroups from './KafkaGroups.vue'
import KafkaMessages from './KafkaMessages.vue'
import KafkaTopic from './KafkaTopic.vue'
import Servers from './Servers.vue'
import Configs from '../Configs.vue'
import KafkaGroup from './KafkaGroup.vue'
import KafkaGroupMember from './KafkaGroupMember.vue'
import KafkaClients from './KafkaClients.vue'
import KafkaClient from './KafkaClient.vue'
import Message from './Message.vue'
import { getRouteName } from '@/composables/dashboard';
import Request from './Request.vue'
import Server from './Server.vue'
import ExportAsyncApi from './export/AsyncAPI.vue'
import { useToolbarItem } from '@/composables/toolbar-items.ts'
import Breadcrumb from '../Breadcrumb.vue'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { useService } from '@/composables/service.ts'
import type { ServiceTab } from '@/composables/service-tabs'

const { service, serviceName, loadState, retry, onServicePage } = useService<KafkaService>('kafka')

const route = useRoute();
const exportAsyncAPIDialogVisible = ref(false)

const tabs = computed<ServiceTab[]>(() => [
    { id: 'topics', label: 'Topics', count: service.value?.topics?.length ?? 0 },
    { id: 'messages', label: 'Messages' },
    { id: 'groups', label: 'Groups' },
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
  [...serviceBreadcrumb('kafka', service.value?.name, route), ...tail.value])
</script>

<template>
    <Breadcrumb :items="breadcrumb" />

    <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <div v-if="$route.name == getRouteName('kafkaService').value && service != null">
        <service-info-card :service="service" type="Kafka" />

        <service-tabs :tabs="tabs" selection-key="message">
            <template #topics>
                <kafka-topics :service="service" />
            </template>
            <template #messages>
                <div class="d-flex justify-content-end mb-2">
                    <router-link :to="{ name: getRouteName('kafkaServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                        Open as tab
                    </router-link>
                </div>
                <div class="card-group">
                    <kafka-messages :service="service" />
                </div>
            </template>
            <template #groups>
                <kafka-groups :service="service" />
            </template>
            <template #servers>
                <servers :service-name="service.name" :servers="service.servers" />
            </template>
            <template #clients>
                <kafka-clients :service="service" />
            </template>
            <template #configs>
                <configs :configs="service.configs" />
            </template>
        </service-tabs>
    </div>
    <div class="card-group" v-if="$route.name == getRouteName('kafkaServiceLog').value && service != null">
        <kafka-messages :service="service" />
    </div>
    <div v-if="service &&$route.matched.some(route => route.name === getRouteName('kafkaTopic').value)">
        <kafka-topic :service="service"></kafka-topic>
    </div>
    <div v-if="$route.name == getRouteName('kafkaGroup').value">
        <kafka-group></kafka-group>
    </div>
    <div v-if="$route.name == getRouteName('kafkaGroupMember').value">
        <kafka-group-member></kafka-group-member>
    </div>
    <div v-if="$route.name == getRouteName('kafkaClient').value">
        <kafka-client></kafka-client>
    </div>
    <div v-if="$route.name == getRouteName('kafkaServer').value">
        <server></server>
    </div>
    <message v-if="$route.name == getRouteName('kafkaMessage').value"></message>
    <request v-if="$route.name == getRouteName('kafkaRequest').value"></request>
    <ExportAsyncApi v-if="service" :service-name="service.name" v-model:visible="exportAsyncAPIDialogVisible" />
</template>
