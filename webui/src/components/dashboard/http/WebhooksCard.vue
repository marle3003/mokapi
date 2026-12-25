<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from '@/router'
import { httpWebhookRoute } from '@/composables/breadcrumb'
import { operationOrderValue } from '@/composables/http'

const props = defineProps<{ service: HttpService }>()
const router = useRouter()

const webhooks = computed(() => [...(props.service.webhooks ?? [])]
    .sort((w1, w2) => w1.name.localeCompare(w2.name))
    .map(webhook => ({
        ...webhook,
        operations: [...webhook.operations].sort((o1, o2) => operationOrderValue(o1) - operationOrderValue(o2)),
    })))

function route(webhook: HttpWebhook, operation: HttpWebhookOperationInfo) {
    return httpWebhookRoute(props.service.name, webhook.name, operation.method)
}

function summary(webhook: HttpWebhook): string | undefined {
    if (webhook.summary) {
        return webhook.summary
    }
    return webhook.operations.length === 1 ? webhook.operations[0]?.summary : undefined
}

function allOperationsDeprecated(webhook: HttpWebhook): boolean {
    return webhook.operations.every(o => o.deprecated)
}

function goToWebhook(webhook: HttpWebhook, openInNewTab = false) {
    if (getSelection()?.toString()) {
        return
    }

    const to = route(webhook, webhook.operations[0]!)
    if (openInNewTab) {
        window.open(router.resolve(to).href, '_blank')
    } else {
        router.push(to)
    }
}
</script>

<template>
    <div class="table-responsive-sm">
        <table class="table dataTable selectable" data-testid="webhooks" aria-label="Webhooks">
            <thead>
                <tr>
                    <th scope="col" class="text-left col-2">Operations</th>
                    <th scope="col" class="text-left">Webhook</th>
                    <th scope="col" class="text-left col-summary">Summary</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="webhook in webhooks" :key="webhook.name" @mouseup.left="goToWebhook(webhook)" @mousedown.middle="goToWebhook(webhook, true)">
                    <td>
                        <router-link v-for="operation in webhook.operations" :key="operation.method" @click.stop class="row-link operation-link" :to="route(webhook, operation)">
                            <span :title="operation.summary" class="badge operation me-1" :class="operation.method">
                                {{ operation.method.toUpperCase() }}
                                <span class="bi bi-exclamation-triangle-fill yellow" style="vertical-align: middle;" v-if="operation.deprecated"></span>
                            </span>
                        </router-link>
                    </td>
                    <td>
                        <router-link @click.stop class="row-link" :class="{ deprecated: allOperationsDeprecated(webhook) }" :title="allOperationsDeprecated(webhook) ? 'deprecated' : undefined" data-row-target :to="route(webhook, webhook.operations[0]!)">
                            {{ webhook.name }}<span v-if="allOperationsDeprecated(webhook)" class="visually-hidden"> deprecated</span>
                        </router-link>
                    </td>
                    <td class="col-summary">{{ summary(webhook) }}</td>
                </tr>
            </tbody>
        </table>
    </div>
</template>
