<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EntryList from '../service/EntryList.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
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
import { keptSubTab, type ServiceTab } from '@/composables/service-tabs'
import { channelTabs, findChannel, logAddress } from '@/composables/channel'
import { channelEntries, useEntryList, type ListEntry } from '@/composables/entry-list'
import { sidesOf } from '@/composables/service-sides'

const route = useRoute();
const sides = computed(() => sidesOf(route))
const framed = computed(() => sides.value !== undefined)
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

// where the list of the frame is: the filter, tags and grouping stay while the service is open, also in another tab
const channelList = useEntryList(() => service.value && channelEntries(service.value), entry => entry, `websocket-${serviceName.value}`)

// a channel that is an instance of a template is listed under the template
const currentChannel = computed(() => findChannel(service.value?.channels, sides.value?.entry)?.channel.name)

// The log on the left is filtered by the channel of the URL while it shows a message of it. It gets the place that the log in the entry has.
const messagesAddress = computed(() => sides.value?.logTab === 'messages' ? logAddress(service.value?.channels, sides.value.entry) : undefined)

// the next channel keeps the sub tab of the open one
function channelTo(entry: ListEntry) {
    const hash = sides.value?.entry ? keptSubTab(route.hash, channelTabs) : undefined
    return { name: getRouteName('websocketChannel').value, params: { service: serviceName.value, channel: entry.name }, hash }
}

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
    <!-- the frame has no breadcrumb: the service is beside the channel -->
    <Breadcrumb v-if="!framed" :items="breadcrumb" />

    <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <service-sides v-if="framed" type-label="WebSocket" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
        selection-key="message" :side-tabs="['channels', 'messages']" :log-tabs="['messages']" :entry-key="sides?.entry" @retry="retry">
        <template #channels="{ position }">
            <entry-list v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="channelList" kind="channels"
                :current="currentChannel" :to="channelTo" />
        </template>
        <template #messages>
            <websocket-messages :service="service!" :address-name="messagesAddress?.addressName" :instance-name="messagesAddress?.instanceName" />
        </template>
        <template #servers>
            <servers :service-name="service!.name" :servers="service!.servers" />
        </template>
        <template #clients>
            <websocket-clients :service="service!" />
        </template>
        <template #configs>
            <configs :configs="service!.configs" />
        </template>

        <template #entry>
            <websocket-channel v-if="service && sides?.entry" :service="service" :name="sides.entry" />
        </template>
        <template #overview>
            <service-overview type="websocket" :service="service!" />
        </template>
    </service-sides>

    <websocket-messages v-if="$route.name == getRouteName('websocketServiceLog').value && service != null" :service="service" />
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
