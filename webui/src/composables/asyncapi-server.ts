import { computed } from 'vue'
import { useRoute } from '@/router'
import { useBreadcrumb } from '@/composables/breadcrumb'
import { useService } from '@/composables/service'

// The server that a server page (Kafka, MQTT, WebSocket) shows: the one of the URL out of the servers of its
// service. It also adds the name of the server to the breadcrumb.
export function useAsyncApiServer<S extends { servers: { name: string }[] }>(type: ServiceType) {
    const route = useRoute()
    const { service, serviceName, loadState } = useService<S>(type)
    const serverName = route.params.server?.toString()

    const server = computed(() => service.value?.servers.find(s => s.name === serverName) as S['servers'][number] | undefined)
    const isLoading = computed(() => loadState.value.status === 'loading')

    useBreadcrumb(() => serverName ? [{ text: serverName }] : [])

    return { serviceName, server, isLoading }
}
