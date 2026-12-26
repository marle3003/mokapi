<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EntryList from '../service/EntryList.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
import HttpPath from './HttpPath.vue'
import HttpWebhookOperation from './HttpWebhookOperation.vue'
import WebhookCalls from './WebhookCalls.vue'
import Requests from './Requests.vue'
import StreamRequests from './StreamRequests.vue'
import Request from './Request.vue'
import Servers from './Servers.vue'
import DetailNotFound from '../DetailNotFound.vue'
import Configs from '../Configs.vue'
import '@/assets/http.css'
import { getRouteName } from '@/composables/dashboard';
import { useToolbarItem } from '@/composables/toolbar-items'
import ExportOpenAPI from './export/OpenAPI.vue'
import ExportBruno from '../export/Bruno.vue'
import Breadcrumb from '../Breadcrumb.vue'
import { httpPathRoute, httpWebhookRoute, provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { useService } from '@/composables/service.ts'
import type { ServiceTab } from '@/composables/service-tabs'
import { hasStreamingOperations } from '@/composables/http-stream-events'
import { orderedMethods, resolveEndpoint, useSelectedMethod } from '@/composables/http-path'
import { httpTags, pathEntries, useEntryList, webhookEntries, type ListEntry } from '@/composables/entry-list'
import { sidesOf } from '@/composables/service-sides'

const route = useRoute()
const { service, serviceName, loadState, retry, onServicePage } = useService<HttpService>('http')

const exportOpenAPIDialogVisible = ref(false)
const exportBrunoDialogVisible = ref(false)

// The path or operation of the URL, which is one view (HttpPath) with a button per method
const endpoint = computed(() => resolveEndpoint(service.value?.paths, endpointSegments()))
const endpointPath = computed(() => endpoint.value && 'path' in endpoint.value ? endpoint.value.path : undefined)

// The method that the path view shows. The log on the left is filtered by it too, so the state is here.
const { methods, selected: selectedMethod } = useSelectedMethod(
    () => endpointPath.value?.operations,
    () => endpoint.value && 'method' in endpoint.value ? endpoint.value.method : undefined,
    () => endpointPath.value?.path,
)

// where the list of the frame is: the filter, tags and grouping stay while the service is open, also in another tab
const pathList = useEntryList(() => service.value && pathEntries(service.value), entry => entry, `http-${serviceName.value}`,
    () => service.value ? httpTags(service.value) : [])

const pathTo = (entry: ListEntry) => httpPathRoute(serviceName.value!, entry.name)

const webhookList = useEntryList(() => service.value && webhookEntries(service.value), entry => entry, `http-${serviceName.value}-webhooks`)

// a click on a webhook shows its first method, like a click on a path
function webhookTo(entry: ListEntry) {
    const operations = service.value?.webhooks?.find(w => w.name === entry.name)?.operations
    return httpWebhookRoute(serviceName.value!, entry.name, orderedMethods(operations)[0]!)
}

const webhook = computed(() => {
    const { webhook: name, method } = route.params
    if (!service.value || route.name !== getRouteName('httpWebhook').value) {
        return null
    }
    const found = service.value.webhooks?.find(w => w.name === name)
    if (!found) {
        return { notFound: `Webhook '${name}'` }
    }
    if (!found.operations.some(o => o.method === method)) {
        return { notFound: `Webhook '${String(method).toUpperCase()} ${name}'` }
    }
    return { name: found.name, method: String(method) }
})

const sides = computed(() => sidesOf(route))
const framed = computed(() => sides.value !== undefined)

// The log on the left is filtered by the path of the URL and the method that the path view shows, while it shows a request of the path.
const requestsEntry = computed(() => sides.value?.logTab === 'requests' && endpointPath.value
    ? { path: endpointPath.value.path, method: selectedMethod.value?.toUpperCase() }
    : undefined)

// The tab Webhooks is a list and a log. The left side shows the calls while one is selected (`#tab-webhooks?request=` or a webhook
// with `?request=`), otherwise the list of the webhooks: the address of the tab alone names the log too, without a selection.
const callsOnLeft = computed(() => sides.value?.logTab === 'webhooks' && sides.value.selection !== undefined)
// the calls on the left are filtered by the webhook of the URL and its method, the calls of all webhooks have no entry
const callsEntry = computed(() => callsOnLeft.value && webhook.value && !webhook.value.notFound ? webhook.value : undefined)

// what the right side shows: a view for another path or webhook is mounted again
const entryKey = computed(() => {
    if (endpoint.value && 'path' in endpoint.value) {
        return endpoint.value.path.path
    }
    return sides.value?.entry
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

function endpointSegments(): string[] {
    const param = route.params.endpoint
    if (!param) {
        return []
    }
    return typeof param === 'string' ? param.split('/') : param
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
    <!-- the frame has no breadcrumb: the service is beside the entry -->
    <Breadcrumb v-if="!framed" :items="breadcrumb" />

    <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

    <service-sides v-if="framed" type-label="HTTP" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
        selection-key="request" :side-tabs="['paths', 'webhooks', 'requests', 'streaming']" :log-tabs="['requests', 'webhooks', 'streaming']" :idle-labels="{ webhooks: 'Calls' }" :entry-key="entryKey" @retry="retry">
        <template #paths="{ position }">
            <entry-list v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="pathList" kind="paths"
                :current="endpoint && 'path' in endpoint ? endpoint.path.path : undefined" :to="pathTo" />
        </template>
        <template #webhooks="{ position }">
            <webhook-calls v-if="callsOnLeft" :service-name="service!.name" :webhook="callsEntry?.name" :method="callsEntry?.method" />
            <entry-list v-else v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="webhookList" kind="webhooks"
                :current="webhook && !webhook.notFound ? webhook.name : undefined" :to="webhookTo" />
        </template>
        <template #requests>
            <requests :service-name="service!.name" :path="requestsEntry?.path" :method="requestsEntry?.method" />
        </template>
        <template #streaming>
            <stream-requests :service-name="service!.name" />
        </template>
        <template #servers>
            <servers :servers="service!.servers" />
        </template>
        <template #configs>
            <configs :configs="service!.configs" />
        </template>

        <template #entry>
            <http-path v-if="service && endpointPath" :service="service" :path="endpointPath" :methods="methods" :selected="selectedMethod" />
            <http-webhook-operation v-if="service && webhook && !webhook.notFound" :service="service" :webhook="webhook.name!" :method="webhook.method!" />
            <detail-not-found v-if="endpoint && 'notFound' in endpoint" :subject="endpoint.notFound" />
            <detail-not-found v-if="webhook?.notFound" :subject="webhook.notFound" />
        </template>
        <!-- without a selection the Webhooks tab shows what happened to them, the name of the service shows the overview -->
        <template #idle>
            <webhook-calls :service-name="service!.name" />
        </template>
        <template #overview>
            <service-overview type="http" :service="service!" :errors="errors" />
        </template>
    </service-sides>

    <requests v-if="$route.name == getRouteName('httpServiceLog').value && service != null" :service-name="service.name" />
    <stream-requests v-if="$route.name == getRouteName('httpServiceStreams').value && service != null" :service-name="service.name" />
    <request v-if="$route.name == getRouteName('httpRequest').value"></request>
    <ExportOpenAPI v-if="service" :service-name="service.name" v-model:visible="exportOpenAPIDialogVisible" />
    <ExportBruno v-if="service" type="http" :service-name="service.name" v-model:visible="exportBrunoDialogVisible" />
</template>
