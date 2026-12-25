<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceStatus from '../ServiceStatus.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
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
import Configs from '../Configs.vue'
import '@/assets/http.css'
import { getRouteName } from '@/composables/dashboard';
import { useToolbarItem } from '@/composables/toolbar-items'
import ExportOpenAPI from './export/OpenAPI.vue'
import ExportBruno from '../export/Bruno.vue'
import Breadcrumb from '../Breadcrumb.vue'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { useService } from '@/composables/service.ts'
import type { ServiceTab } from '@/composables/service-tabs'
import { hasStreamingOperations } from '@/composables/http-stream-events'

const route = useRoute()
const { service, serviceName, loadState, retry, onServicePage } = useService<HttpService>('http')

const exportOpenAPIDialogVisible = ref(false)
const exportBrunoDialogVisible = ref(false)

const endpoint = computed(() => {
    const endpoint = getEndpoint()
    if (!service.value || !endpoint){
        return null
    }

    for (const p of service.value.paths ?? []){
        if (p.path.substring(1) == endpoint){
            return {path: p}
        }
    }

    const segments = endpoint.split('/')
    const method = segments.pop()
    const path = segments.join('/')
    for (const p of service.value.paths ?? []){
        if (p.path.substring(1) === path){
            const operation = p.operations?.find((op) => op.method === method)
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

const tabs = computed<ServiceTab[]>(() => [
    { id: 'paths', label: 'Paths', count: service.value?.paths?.length ?? 0 },
    ...(service.value?.webhooks?.length ? [{ id: 'webhooks', label: 'Webhooks' }] : []),
    { id: 'requests', label: 'Requests' },
    ...(hasStreaming.value ? [{ id: 'streaming', label: 'Streaming' }] : []),
    { id: 'servers', label: 'Servers' },
    { id: 'configs', label: 'Configs' },
])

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
// the errors of the specification: of its paths and of their operations
const errors = computed(() => {
    const errors: Error[] = []
    for (const path of service.value?.paths ?? []) {
        if (path.status !== 'valid' && path.errors) {
            errors.push(...path.errors)
        }
        for (const op of path.operations ?? []) {
            if (op.status !== 'valid' && op.errors) {
                errors.push(...op.errors)
            }
        }
    }
    return errors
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

    <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <div v-if="$route.name == getRouteName('httpService').value && service != null">
        <service-info-card :service="service" type="HTTP" />
        <service-status :errors="errors" />

        <service-tabs :tabs="tabs" selection-key="request">
            <template #paths>
                <endpoints-card :service="service" />
            </template>
            <template #webhooks>
                <webhooks-card :service="service" />
                <div class="card-group">
                    <webhook-calls :service-name="service.name" />
                </div>
            </template>
            <template #requests>
                <div class="d-flex justify-content-end mb-2">
                    <router-link :to="{ name: getRouteName('httpServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                        Open as tab
                    </router-link>
                </div>
                <div class="card-group">
                    <requests :service-name="service.name" />
                </div>
            </template>
            <template #streaming>
                <div class="d-flex justify-content-end mb-2">
                    <router-link :to="{ name: getRouteName('httpServiceStreams').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
                        Open as tab
                    </router-link>
                </div>
                <div class="card-group">
                    <stream-requests :service-name="service.name" />
                </div>
            </template>
            <template #servers>
                <servers :servers="service.servers" />
            </template>
            <template #configs>
                <configs :configs="service.configs" />
            </template>
        </service-tabs>
        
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
