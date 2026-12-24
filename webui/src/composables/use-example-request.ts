import { computed, ref, watch } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import type { HttpRequestLogProps } from '@/composables/use-http-request-log'

// The `curl` command of an empty request log: the first GET of the place of the log that needs no
// values, on the server of its API. `apis` are the names of the APIs in the order of their list,
// only the first one with such a request is used. Nothing is loaded unless `needed`, and nothing
// in the demo, which answers no request.
export function useExampleRequest(place: HttpRequestLogProps, apis: () => string[], needed: () => boolean) {
    const { dashboard, getMode } = useDashboard()

    const candidates = computed(() => needed() && getMode() !== 'demo'
        ? (place.serviceName ? [place.serviceName] : apis())
        : [])
    // the APIs are asked one by one, until one of them has a request
    const index = ref(0)
    watch(() => candidates.value.join('\n'), () => { index.value = 0 })
    const api = computed(() => candidates.value[index.value])

    const command = ref<string>()
    watch(api, (name, _, onCleanup) => {
        command.value = undefined
        if (!name) {
            return
        }
        const service = dashboard.value.getService(name, 'http')
        const operations = dashboard.value.getHttpOperations(name)
        const stop = watch(
            () => [service.isLoading.value, operations.isLoading.value, service.service.value, operations.operations.value] as const,
            ([loadingService, loadingOperations, info, list]) => {
                if (loadingService || loadingOperations) {
                    return
                }
                const url = exampleUrl((info as HttpService | null)?.servers, list, place)
                if (url) {
                    command.value = `curl ${shellArgument(url)}`
                } else if (!command.value) {
                    index.value++
                }
            },
            { immediate: true },
        )
        onCleanup(() => {
            stop()
            service.close()
            operations.close()
        })
    }, { immediate: true })

    return command
}

function exampleUrl(servers: HttpServer[] | undefined, operations: HttpOperation[] | null, place: HttpRequestLogProps): string | undefined {
    const server = servers?.find(s => isCallable(s.url))
    const operation = operations?.find(o => o.method.toUpperCase() === 'GET'
        && (!place.method || place.method.toUpperCase() === 'GET')
        && (!place.path || o.path === place.path)
        && !o.path.includes('{')
        && !o.parameters?.some(p => p.required))
    return server && operation ? server.url.replace(/\/$/, '') + operation.path : undefined
}

// absolute, with a host and without variables
function isCallable(url: string): boolean {
    if (!/^https?:\/\//.test(url) || url.includes('{')) {
        return false
    }
    try {
        return !!new URL(url).host
    } catch {
        return false
    }
}

// the URL comes from the specification, which must not add commands to the one that is copied
function shellArgument(value: string): string {
    return /^[\w.~:/%@+,=-]+$/.test(value) ? value : `'${value.replace(/'/g, `'\\''`)}'`
}
