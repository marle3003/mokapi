import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { configLabel, httpEventOperationRoute, httpServiceRoute, httpWebhookRoute } from '@/composables/breadcrumb'
import { getRouteName, useDashboard } from '@/composables/dashboard'

// Where a recorded request or webhook call leads to: its operation or webhook, the script that
// sent it and its API. A link that the request doesn't have is undefined.
export function useHttpRequestLinks(event: () => ServiceEvent) {
    const route = useRoute()
    const { dashboard } = useDashboard()
    const scriptId = computed(() => (event().data as HttpEventData).script)

    // the file name of the script that sent the webhook, the id of its config until it is loaded
    const scriptLabel = ref<string>()
    watch(scriptId, (id, _, onCleanup) => {
        scriptLabel.value = undefined
        if (!id) {
            return
        }
        const { config, close } = dashboard.value.getConfig(id)
        const stop = watch(config, c => { scriptLabel.value = c ? configLabel(c.url) : undefined }, { immediate: true })
        onCleanup(() => { stop(); close() })
    }, { immediate: true })

    const scriptLink = computed(() => scriptId.value
        ? { to: { name: getRouteName('config').value, params: { id: scriptId.value } }, name: scriptLabel.value ?? scriptId.value }
        : undefined)
    const webhookRoute = computed(() => {
        const { name, webhook, method } = event().traits
        return webhook && method ? httpWebhookRoute(name, webhook, method) : undefined
    })
    const operationRoute = computed(() => httpEventOperationRoute(event().traits))
    const apiRoute = computed(() => {
        const { name, webhook } = event().traits
        return !webhook && name ? { ...httpServiceRoute(name), query: { refresh: route.query.refresh } } : undefined
    })

    return { webhookRoute, operationRoute, apiRoute, scriptLink }
}
