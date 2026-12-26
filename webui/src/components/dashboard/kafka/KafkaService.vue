<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EntryList from '../service/EntryList.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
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
import { keptSubTab, type ServiceTab } from '@/composables/service-tabs'
import { findChannel, kafkaTopicTabs, logAddress } from '@/composables/channel'
import { topicEntries, useEntryList, type ListEntry } from '@/composables/entry-list'
import { sidesOf } from '@/composables/service-sides'

const { service, serviceName, loadState, retry, onServicePage } = useService<KafkaService>('kafka')

const route = useRoute();
const sides = computed(() => sidesOf(route))
const framed = computed(() => sides.value !== undefined)
const exportAsyncAPIDialogVisible = ref(false)

const tabs = computed<ServiceTab[]>(() => [
    { id: 'topics', label: 'Topics', count: service.value?.topics?.length ?? 0 },
    { id: 'messages', label: 'Messages' },
    { id: 'groups', label: 'Groups' },
    { id: 'servers', label: 'Servers' },
    { id: 'clients', label: 'Clients' },
    { id: 'configs', label: 'Configs' },
])

// where the list of the frame is: the filter, tags and grouping stay while the service is open, also in another tab
const topicList = useEntryList(() => service.value && topicEntries(service.value), entry => entry, `kafka-${serviceName.value}`)

// a topic that is an instance of a template is listed under the template
const currentTopic = computed(() => findChannel(service.value?.topics, sides.value?.entry)?.channel.name)

// The log on the left is filtered by the topic of the URL while it shows a message of it. It gets the place that the log in the entry has.
const messagesAddress = computed(() => sides.value?.logTab === 'messages' ? logAddress(service.value?.topics, sides.value.entry) : undefined)

// the next topic keeps the sub tab of the open one if it has that tab
function topicTo(entry: ListEntry) {
    const next = findChannel(service.value?.topics, entry.name)
    const hash = sides.value?.entry ? keptSubTab(route.hash, kafkaTopicTabs(next)) : undefined
    return { name: getRouteName('kafkaTopic').value, params: { service: serviceName.value, topic: entry.name }, hash }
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
  [...serviceBreadcrumb('kafka', service.value?.name, route), ...tail.value])
</script>

<template>
    <!-- the frame has no breadcrumb: the service is beside the topic -->
    <Breadcrumb v-if="!framed" :items="breadcrumb" />

    <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <service-sides v-if="framed" type-label="Kafka" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
        selection-key="message" :side-tabs="['topics', 'messages']" :log-tabs="['messages']" :entry-key="sides?.entry" @retry="retry">
        <template #topics="{ position }">
            <entry-list v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="topicList" kind="topics"
                :current="currentTopic" :to="topicTo" />
        </template>
        <template #messages>
            <kafka-messages :service="service!" :address-name="messagesAddress?.addressName" :instance-name="messagesAddress?.instanceName" />
        </template>
        <template #groups>
            <kafka-groups :service="service!" />
        </template>
        <template #servers>
            <servers :service-name="service!.name" :servers="service!.servers" />
        </template>
        <template #clients>
            <kafka-clients :service="service!" />
        </template>
        <template #configs>
            <configs :configs="service!.configs" />
        </template>

        <template #entry>
            <kafka-topic v-if="service && sides?.entry" :service="service" :name="sides.entry" />
        </template>
        <template #overview>
            <service-overview type="kafka" :service="service!" />
        </template>
    </service-sides>

    <kafka-messages v-if="$route.name == getRouteName('kafkaServiceLog').value && service != null" :service="service" />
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
