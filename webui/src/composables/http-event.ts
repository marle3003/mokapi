import { computed, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import type { ServiceLoadState } from '@/composables/service'

// A recorded HTTP request by id, with the OpenAPI operation that handled it or, for a webhook call,
// the webhook operation (when it is still known), and the load state to tell a failed load from a missing
// request. Used by the full view of a request and by the detail panel of the request log.
export function useHttpEvent(id: MaybeRefOrGetter<string>) {
    const { dashboard } = useDashboard()

    const res = shallowRef<ReturnType<typeof dashboard.value.getEvent>>()
    const event = computed(() => res.value?.event.value)

    // Like a service view: a failed reload keeps the request that is shown, the view puts the failure beside it.
    const state = computed<ServiceLoadState>(() => {
        if (res.value?.notFound.value) return { status: 'notFound' }
        if (res.value?.error.value) return { status: 'failed', reason: res.value.error.value }
        return event.value ? { status: 'ready' } : { status: 'loading' }
    })
    const retry = () => res.value?.refresh()

    watch([dashboard, () => toValue(id)], ([db, eventId], _, onCleanup) => {
        const r = db.getEvent(eventId)
        res.value = r
        onCleanup(() => r.close())
    }, { immediate: true })

    const eventData = computed(() => {
        if (!event.value) {
            return undefined
        }
        return <HttpEventData>event.value.data
    })

    const opsRes = shallowRef<ReturnType<typeof dashboard.value.getHttpOperations>>()

    watch(
        () => {
            const t = event.value?.traits
            return [t?.name, t?.path, t?.method?.toLowerCase(), t?.webhook] as const
        },
        ([name, path, method, webhook], _, onCleanup) => {
            if (!name) {
                opsRes.value = undefined
                return
            }
            const r = webhook
                ? dashboard.value.getHttpWebhooks(name, webhook, method)
                : dashboard.value.getHttpOperations(name, path, method)
            opsRes.value = r
            onCleanup(() => r.close?.())
        },
        { immediate: true }
    )

    const operation = computed(() => opsRes.value?.operations.value?.[0])

    const responseContentType = computed(() => eventData.value?.response?.headers?.['Content-Type'] ?? '')

    return { event, eventData, state, retry, operation, responseContentType }
}
