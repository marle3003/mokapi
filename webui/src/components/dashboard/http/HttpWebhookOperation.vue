<script setup lang="ts">
import { computed, onUnmounted, type PropType } from 'vue'
import HttpOperationView from './HttpOperationView.vue'
import MethodButtons from './MethodButtons.vue'
import OperationLoadNotice from './OperationLoadNotice.vue'
import WebhookCalls from './WebhookCalls.vue'
import { useDashboard } from '@/composables/dashboard'
import { httpWebhookRoute } from '@/composables/breadcrumb'
import { orderedMethods } from '@/composables/http-path'
import { useOperationLoad } from '@/composables/http-operation-load'

// A webhook and its operations in one view, like a path: the buttons switch the method, which the URL shows. The view
// loads the operations of the webhook once, so a switch has no loading gap.
const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    webhook: { type: String, required: true },
    // none for a webhook without operations
    method: String,
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpWebhooks(props.service.name, props.webhook)
onUnmounted(() => {
    result.close()
})

const { operation, state, hasData, missing, retry } = useOperationLoad(result, () => props.method)

const operations = computed(() => {
    const listed = props.service.webhooks?.find(w => w.name === props.webhook)?.operations
    return orderedMethods(listed).map(method => listed!.find(o => o.method === method)!)
})
</script>

<template>
    <div class="http-path" data-testid="http-webhook">
        <div class="path-header">
            <h1 class="path-title" data-testid="webhook">{{ webhook }}</h1>
        </div>
        <method-buttons v-if="operations.length > 0" :operations="operations" :selected="method" :to="m => httpWebhookRoute(service.name, webhook, m)" />
        <p v-else class="path-empty">This webhook has no operations.</p>

        <operation-load-notice v-if="method" :state="state" :has-data="hasData" :missing="missing" :subject="`the webhook &quot;${webhook}&quot;`"
            :operation-name="`${method.toUpperCase()} ${webhook}`" @retry="retry" />
        <!-- a webhook has no path, so there are no example path parameters. The view belongs to its method like the one of a path. -->
        <http-operation-view v-if="operation" :key="method" :operation="operation" path="">
            <webhook-calls :service-name="service.name" :webhook="webhook" :method="method" />
        </http-operation-view>
    </div>
</template>
