<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceStatus from '../ServiceStatus.vue'
import EndpointsCard from './EndpointsCard.vue'
import HttpPath from './HttpPath.vue'
import HttpOperation from './HttpOperation.vue'
import HttpWebhookOperation from './HttpWebhookOperation.vue'
import WebhooksCard from './WebhooksCard.vue'
import WebhookCalls from './WebhookCalls.vue'
import Requests from './Requests.vue'
import StreamRequests from './StreamRequests.vue'
import Request from './Request.vue'
import Servers from './Servers.vue'
import Message from '@/components/Message.vue'
import ConfigCard from '../ConfigCard.vue'
import '@/assets/http.css'
import { getRouteName } from '@/composables/dashboard';
import { useRouter } from '@/router'
import { useToolbarItem } from '@/composables/toolbar-items'
import ExportOpenAPI from './export/OpenAPI.vue'
import ExportBruno from '../export/Bruno.vue'
import Breadcrumb from '../Breadcrumb.vue'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { useService } from '@/composables/service.ts'
import { withSelection } from '@/composables/log-selection'
import { hasStreamingOperations } from '@/composables/http-stream-events'

const route = useRoute()
const router = useRouter();
const { service } = useService<HttpService>('http')

const exportOpenAPIDialogVisible = ref(false)
const exportBrunoDialogVisible = ref(false)

const endpoint = computed(() => {
    const endpoint = getEndpoint()
    if (!service.value || !endpoint){
        return null
    }

    for (const p of service.value.paths){
        if (p.path.substring(1) == endpoint){
            return {path: p}
        }
    }

    const segments = endpoint.split('/')
    const method = segments.pop()
    const path = segments.join('/')
    for (const p of service.value.paths){
        if (p.path.substring(1) === path){
            const operation = p.operations.find((op) => op.method === method)
            if (!operation) {
                return { path: p, error: `Endpoint '${method?.toUpperCase()} ${p.path}' not found`}
            }
            return {path: p, operation: operation}
        }
    }

    return { error: `Path '${endpoint}' not found`}
})

const webhook = computed(() => {
    const { webhook: name, method } = route.params
    if (!service.value || route.name !== getRouteName('httpWebhook').value) {
        return null
    }
    const found = service.value.webhooks?.find(w => w.name === name)
    if (!found) {
        return { error: `Webhook '${name}' not found` }
    }
    if (!found.operations.some(o => o.method === method)) {
        return { error: `Webhook '${String(method).toUpperCase()} ${name}' not found` }
    }
    return { name: found.name, method: String(method) }
})

const hasStreaming = computed(() => hasStreamingOperations(service.value))

const activeTab = ref('tab-paths');

function setTab(tab: string) {
    router.replace({
        query: withSelection(route.query, 'request', undefined),
        hash: `#${tab}`
    });
}
watch(() => route.hash, (hash: string) => {
        activeTab.value = hash ? hash.slice(1) : 'tab-paths'
    },
    { immediate: true }
)

function getEndpoint() {
    const param = route.params.endpoint
    if (!param) {
        return undefined
    }
    if (typeof param === 'string'){
        return param.toString()
    } else {
        return param.join('/')
    }
}

function endpointNotFoundMessage(msg: string | undefined) {
    if (msg) {
        return msg
    }
    return "not found"
}
const status = computed(() => {
    if (!service.value) {
        return { status: 'valid', errors: [] }
    }
    let status = 'valid'
    const errors: Error[] = []
    for (const path of service.value.paths) {
        if (path.status !== 'valid') {
            if (status === 'valid') {
                status = path.status
            }
            if (path.errors) {
                errors.push(...path.errors)
            }
        }
        for (const op of path.operations) {
            if (op.status === 'valid') {
                continue
            }
            if (status === 'valid') {
                status = op.status
            }
            if (op.errors) {
                errors.push(...op.errors)
            }
        }
    }
    return { status, errors }
})

useToolbarItem(
    {
        label: 'OpenAPI specification',
        icon: 'bi-file-earmark-code',
        onClick: () => {
            exportOpenAPIDialogVisible.value = true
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
  [...serviceBreadcrumb('http', service.value?.name, route), ...tail.value])
</script>

<template>
    <Breadcrumb :items="breadcrumb" />

    <div v-if="$route.name == getRouteName('httpService').value && service != null">
        <div class="card-group">
            <service-info-card :service="service" type="HTTP" :status="status.status" />
        </div>
        <div class="card-group" v-if="status.status !== 'valid'">
            <service-status :errors="status.errors" />
        </div>

        <div class="card-group">
            <section class="card" aria-label="Service Data">
                <div class="card-body">
                    <div class="nav card-tabs" id="myTab" role="tablist">
                        <button :class="{ active: activeTab === 'tab-paths' }" :aria-selected="activeTab === 'tab-paths'" id="tab-paths" type="button" role="tab"
                            aria-controls="paths-pane" @click="setTab('tab-paths')">
                            Paths
                        </button>
                        <button v-if="service.webhooks?.length" :class="{ active: activeTab === 'tab-webhooks' }" :aria-selected="activeTab === 'tab-webhooks'" id="tab-webhooks" type="button" role="tab"
                            aria-controls="webhooks-pane" @click="setTab('tab-webhooks')">
                            Webhooks
                        </button>
                        <button :class="{ active: activeTab === 'tab-requests' }" :aria-selected="activeTab === 'tab-requests'" id="tab-requests" type="button" role="tab"
                            aria-controls="requests-pane" @click="setTab('tab-requests')">
                            Requests
                        </button>
                        <button v-if="hasStreaming" :class="{ active: activeTab === 'tab-streaming' }" :aria-selected="activeTab === 'tab-streaming'" id="tab-streaming" type="button" role="tab"
                            aria-controls="streaming-pane" @click="setTab('tab-streaming')">
                            Streaming
                        </button>
                        <button :class="{ active: activeTab === 'tab-servers' }" :aria-selected="activeTab === 'tab-servers'" id="tab-servers" type="button" role="tab"
                            aria-controls="servers-pane" @click="setTab('tab-servers')">
                            Servers
                        </button>
                        <button :class="{ active: activeTab === 'tab-configs' }" :aria-selected="activeTab === 'tab-configs'" id="tab-configs" type="button"
                            role="tab" aria-controls="configs-pane" @click="setTab('tab-configs')">
                            Configs
                        </button>
                    </div>
                    <div class="tab-content">
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-paths' }" id="paths-pane"
                            role="tabpanel" aria-labelledby="paths-tab">
                            <div class="card-group">
                                <endpoints-card :service="service" />
                            </div>
                        </div>
                        <!-- v-if: the log reloads while it is mounted, so a hidden one would poll -->
                        <div v-if="service.webhooks?.length && activeTab === 'tab-webhooks'" class="tab-pane fade show active" id="webhooks-pane"
                            role="tabpanel" aria-labelledby="tab-webhooks">
                            <div class="card-group">
                                <webhooks-card :service="service" />
                            </div>
                            <div class="card-group">
                                <webhook-calls :service-name="service.name" />
                            </div>
                        </div>
                        <div v-if="activeTab === 'tab-requests'" class="tab-pane fade show active" id="requests-pane"
                            role="tabpanel" aria-labelledby="tab-requests">
                            <div class="d-flex justify-content-end mb-2">
                                <router-link :to="{ name: getRouteName('httpServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                                    Open as tab
                                </router-link>
                            </div>
                            <div class="card-group">
                                <requests :service-name="service.name" />
                            </div>
                        </div>
                        <div v-if="hasStreaming && activeTab === 'tab-streaming'" class="tab-pane fade show active" id="streaming-pane"
                            role="tabpanel" aria-labelledby="tab-streaming">
                            <div class="d-flex justify-content-end mb-2">
                                <router-link :to="{ name: getRouteName('httpServiceStreams').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                                    Open as tab
                                </router-link>
                            </div>
                            <div class="card-group">
                                <stream-requests :service-name="service.name" />
                            </div>
                        </div>
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-servers' }" id="servers-pane"
                            role="tabpanel" aria-labelledby="servers-tab">
                            <servers :servers="service.servers" />
                        </div>
                        <div class="tab-pane fade" :class="{ 'show active': activeTab === 'tab-configs' }" id="configs-pane"
                            role="tabpanel" aria-labelledby="configs-tab">
                            <config-card :configs="service.configs" />
                        </div>
                    </div>
                </div>
            </section>
        </div>        
        
    </div>
    <div class="card-group" v-if="$route.name == getRouteName('httpServiceLog').value && service != null">
        <requests :service-name="service.name" />
    </div>
    <div class="card-group" v-if="$route.name == getRouteName('httpServiceStreams').value && service != null">
        <stream-requests :service-name="service.name" />
    </div>
    <request v-if="$route.name == getRouteName('httpRequest').value"></request>
    <http-path v-if="service && endpoint && endpoint.path && !endpoint.operation && !endpoint.error" :service="service" :path="endpoint.path" />
    <http-operation v-if="service && endpoint && endpoint.operation" :service="service" :path="endpoint.path" :method="endpoint.operation.method" />
    <http-webhook-operation v-if="service && webhook && !webhook.error" :service="service" :webhook="webhook.name!" :method="webhook.method!" />
    <message v-if="webhook?.error" :message="webhook.error"></message>
    <div v-if="$route.name == getRouteName('httpEndpoint').value && endpoint && endpoint.error">
        <message :message="endpointNotFoundMessage(endpoint?.error)"></message>
    </div>
    <ExportOpenAPI v-if="service" :service-name="service.name" v-model:visible="exportOpenAPIDialogVisible" />
    <ExportBruno v-if="service" type="http" :service-name="service.name" v-model:visible="exportBrunoDialogVisible" />
</template>

<style scoped>
.tab-pane {
    padding: 0;
    padding-top: 1rem;
}
</style>