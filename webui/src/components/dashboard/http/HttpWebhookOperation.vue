<script setup lang="ts">
import { computed, onUnmounted, type PropType, type Ref } from 'vue'
import HttpOperationView from './HttpOperationView.vue'
import WebhookCalls from './WebhookCalls.vue'
import { useDashboard } from '@/composables/dashboard'
import { httpWebhooksRoute, useBreadcrumb } from '@/composables/breadcrumb'

const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    webhook: { type: String, required: true },
    method: { type: String, required: true },
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpWebhooks(props.service.name, props.webhook, props.method)
const operations = result.operations as Ref<HttpOperation[] | null>
onUnmounted(() => {
    result.close()
})

const operation = computed(() => operations.value?.[0] ?? null)

useBreadcrumb(() => [
    { text: 'Webhooks', to: httpWebhooksRoute(props.service.name) },
    { text: props.webhook },
    { text: props.method.toUpperCase() },
])
</script>

<template>
    <!-- a webhook has no path, so there are no example path parameters -->
    <http-operation-view v-if="operation" :operation="operation" path="">
        <template #target>
            <span data-testid="webhook">&nbsp;{{ webhook }}</span>
        </template>
        <webhook-calls :service-name="service.name" :webhook="webhook" :method="method" />
    </http-operation-view>
</template>
