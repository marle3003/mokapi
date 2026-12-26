<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EntryList from '../service/EntryList.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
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
import { keptSubTab, type ServiceTab } from '@/composables/service-tabs'
import { channelTabs, findChannel, logAddress } from '@/composables/channel'
import { topicEntries, useEntryList, type ListEntry } from '@/composables/entry-list'
import { sidesOf } from '@/composables/service-sides'

const { service, serviceName, loadState, retry, onServicePage } = useService<MqttService>('mqtt')

const route = useRoute();
const sides = computed(() => sidesOf(route))
const framed = computed(() => sides.value !== undefined)
const exportAsyncAPIDialogVisible = ref(false)

const tabs = computed<ServiceTab[]>(() => [
    { id: 'topics', label: 'Topics', count: service.value?.topics?.length ?? 0 },
    { id: 'messages', label: 'Messages' },
    { id: 'servers', label: 'Servers' },
    { id: 'clients', label: 'Clients' },
    { id: 'configs', label: 'Configs' },
])

// where the list of the frame is: the filter, tags and grouping stay while the service is open, also in another tab
const topicList = useEntryList(() => service.value && topicEntries(service.value), entry => entry, `mqtt-${serviceName.value}`)

// a topic that is an instance of a template is listed under the template
const currentTopic = computed(() => findChannel(service.value?.topics, sides.value?.entry)?.channel.name)

// The log on the left is filtered by the topic of the URL while it shows a message of it. It gets the place that the log in the entry has.
const messagesAddress = computed(() => sides.value?.logTab === 'messages' ? logAddress(service.value?.topics, sides.value.entry) : undefined)

// the next topic keeps the sub tab of the open one
function topicTo(entry: ListEntry) {
    const hash = sides.value?.entry ? keptSubTab(route.hash, channelTabs) : undefined
    return { name: getRouteName('mqttTopic').value, params: { service: serviceName.value, topic: entry.name }, hash }
}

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
    <!-- the frame has no breadcrumb: the service is beside the topic -->
    <Breadcrumb v-if="!framed" :items="breadcrumb" />

    <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <service-sides v-if="framed" type-label="MQTT" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
        selection-key="message" :side-tabs="['topics', 'messages']" :log-tabs="['messages']" :entry-key="sides?.entry" @retry="retry">
        <template #topics="{ position }">
            <entry-list v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="topicList" kind="topics"
                :current="currentTopic" :to="topicTo" />
        </template>
        <template #messages>
            <mqtt-messages :service="service!" :address-name="messagesAddress?.addressName" :instance-name="messagesAddress?.instanceName" />
        </template>
        <template #servers>
            <servers :service-name="service!.name" :servers="service!.servers" />
        </template>
        <template #clients>
            <mqtt-clients :service="service!" />
        </template>
        <template #configs>
            <configs :configs="service!.configs" />
        </template>

        <template #entry>
            <mqtt-topic v-if="service && sides?.entry" :service="service" :name="sides.entry" />
        </template>
        <template #overview>
            <service-overview type="mqtt" :service="service!" />
        </template>
    </service-sides>

    <mqtt-messages v-if="$route.name == getRouteName('mqttServiceLog').value && service != null" :service="service" />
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
