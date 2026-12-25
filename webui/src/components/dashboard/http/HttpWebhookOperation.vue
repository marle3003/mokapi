<script setup lang="ts">
import { onUnmounted, type PropType } from 'vue'
import HttpOperationView from './HttpOperationView.vue'
import OperationLoadNotice from './OperationLoadNotice.vue'
import WebhookCalls from './WebhookCalls.vue'
import { useDashboard } from '@/composables/dashboard'
import { httpWebhooksRoute, useBreadcrumb } from '@/composables/breadcrumb'
import { useOperationLoad } from '@/composables/http-operation-load'

const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    webhook: { type: String, required: true },
    method: { type: String, required: true },
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpWebhooks(props.service.name, props.webhook, props.method)
onUnmounted(() => {
    result.close()
})

const { operation, state, hasData, missing, retry } = useOperationLoad(result, () => props.method)

useBreadcrumb(() => [
    { text: 'Webhooks', to: httpWebhooksRoute(props.service.name) },
    { text: props.webhook },
    { text: props.method.toUpperCase() },
])
</script>

<template>
    <operation-load-notice :state="state" :has-data="hasData" :missing="missing" :subject="`the webhook &quot;${webhook}&quot;`"
        :operation-name="`${method.toUpperCase()} ${webhook}`" @retry="retry" />
    <!-- a webhook has no path, so there are no example path parameters -->
    <http-operation-view v-if="operation" :operation="operation" path="">
        <template #target>
            <h1 class="path-title" data-testid="webhook">{{ webhook }}</h1>
        </template>
        <webhook-calls :service-name="service.name" :webhook="webhook" :method="method" />
    </http-operation-view>
</template>
