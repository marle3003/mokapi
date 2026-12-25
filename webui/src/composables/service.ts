// composables/service.ts
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { getRouteName, useDashboard } from '@/composables/dashboard'
import type { ServiceResult } from '@/types/dashboard'

/**
 * What a service view shows instead of the service:
 * - `loading`: nothing has arrived yet
 * - `ready`: the service is there and the latest request succeeded
 * - `notFound`: Mokapi doesn't know the service
 * - `failed`: the latest request failed, `reason` says why. `service` is still set if an earlier request
 *   succeeded, so a view can show the old data beside the failure. Call `retry` to ask again.
 */
export type ServiceLoadState =
  | { status: 'loading' }
  | { status: 'ready' }
  | { status: 'notFound' }
  | { status: 'failed', reason: string }

export function useService<S>(type: ServiceType) {
  const route = useRoute()
  const { dashboard } = useDashboard()

  const serviceName = computed(() => route.params.service?.toString())
  const result = ref<ServiceResult | null>(null)

  watch([dashboard, serviceName], ([db, name], _, onCleanup) => {
    result.value = null
    if (!name) return

    const res = db.getService(name, type)
    result.value = res
    onCleanup(() => res.close())
  }, { immediate: true })

  const service = computed(() => (result.value?.service ?? undefined) as S | undefined)

  const loadState = computed<ServiceLoadState>(() => {
    const { error, notFound, service } = result.value ?? {}
    if (notFound) return { status: 'notFound' }
    if (error) return { status: 'failed', reason: error }
    return service ? { status: 'ready' } : { status: 'loading' }
  })

  const retry = () => result.value?.refresh()

  // The pages that show the service itself: its view, its log as a page of its own and (HTTP) its streams.
  // Other routes with the service in the URL (a path, a topic, ...) show what they bring.
  const servicePages = ['Service', 'ServiceLog', 'ServiceStreams'].map(page => getRouteName(`${type}${page}`))
  const onServicePage = computed(() => servicePages.some(page => page.value === route.name))

  return { service, serviceName, loadState, retry, onServicePage }
}
