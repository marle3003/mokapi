<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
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
import { useRouter } from '@/router'
import '@/assets/mqtt.css'
import ExportAsyncApi from './export/AsyncAPI.vue'
import ExportBruno from '../export/Bruno.vue'
import { useToolbarItem } from '@/composables/toolbar-items.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import Breadcrumb from '../Breadcrumb.vue'
import { useService } from '@/composables/service.ts'
import { withSelection } from '@/composables/log-selection'

const route = useRoute();
const router = useRouter();
const { service } = useService<WebsocketService>('websocket')
const exportAsyncAPIDialogVisible = ref(false)
const exportBrunoDialogVisible = ref(false)
const activeTab = ref('tab-channels');

function setTab(tab: string) {
    router.replace({
        query: withSelection(route.query, 'message', undefined),
        hash: `#${tab}`
    });
}
watch(() => route.hash, (hash) => {
        activeTab.value = hash ? hash.slice(1) : 'tab-channels'
    },
    { immediate: true }
)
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

    <div v-if="$route.name == getRouteName('websocketService').value && service != null">
        <div class="card-group">
            <service-info-card :service="service" type="Websocket" />
        </div>

        <div class="card-group">
            <section class="card" aria-label="Service Data">
                <div class="card-body">
                    <div class="nav card-tabs" id="myTab" role="tablist">
                        <button :class="{ active: activeTab === 'tab-channels' }" :aria-selected="activeTab === 'tab-channels'" id="channels-tab" type="button" role="tab"
                            aria-controls="channels-pane" @click="setTab('tab-channels')">
                            Channels
                        </button>
                        <button :class="{ active: activeTab === 'tab-messages' }" :aria-selected="activeTab === 'tab-messages'" id="messages-tab" type="button" role="tab"
                            aria-controls="messages-pane" @click="setTab('tab-messages')">
                            Messages
                        </button>
                        <button :class="{ active: activeTab === 'tab-servers' }" :aria-selected="activeTab === 'tab-servers'" id="servers-tab" type="button"
                            role="tab" aria-controls="servers" @click="setTab('tab-servers')">
                            Servers
                        </button>
                        <button :class="{ active: activeTab === 'tab-clients' }" :aria-selected="activeTab === 'tab-clients'" id="clients-tab" type="button"
                            role="tab" aria-controls="clients" @click="setTab('tab-clients')">
                            Clients
                        </button>
                        <button :class="{ active: activeTab === 'tab-configs' }" :aria-selected="activeTab === 'tab-configs'" id="configs-tab" type="button"
                            role="tab" aria-controls="configs" @click="setTab('tab-configs')">
                            Configs
                        </button>
                    </div>
                    <div class="tab-content">
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-channels' }" id="channels-pane"
                            role="tabpanel" aria-labelledby="channels-tab">
                            <websocket-channels :service="service" />
                        </div>
                        <!-- v-if: the log reloads while it is mounted, so a hidden one would poll -->
                        <div v-if="activeTab === 'tab-messages'" class="tab-pane fade show active" id="messages-pane"
                            role="tabpanel" aria-labelledby="messages-tab">
                            <div class="d-flex justify-content-end mb-2">
                                <router-link :to="{ name: getRouteName('websocketServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                                    Open as tab
                                </router-link>
                            </div>
                            <div class="card-group">
                                <websocket-messages :service="service" />
                            </div>
                        </div>
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-servers' }" id="servers"
                            role="tabpanel" aria-labelledby="servers-tab">
                            <servers :service-name="service.name" :servers="service.servers" />
                        </div>
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-clients' }" id="clients"
                            role="tabpanel" aria-labelledby="clients-tab">
                            <websocket-clients :service="service" />
                        </div>
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-configs' }" id="configs"
                            role="tabpanel" aria-labelledby="configs-tab">
                            <configs :configs="service.configs" />
                        </div>
                    </div>
                </div>
            </section>
        </div>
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

<style scoped>
.tab-pane {
    padding: 0;
    padding-top: 1rem;
}
</style>