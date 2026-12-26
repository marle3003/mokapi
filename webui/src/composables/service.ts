// composables/service.ts
import { computed, ref, toValue, watch, type MaybeRefOrGetter } from 'vue'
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

/**
 * The load state of anything that is fetched: a service, an event or a mail. A 404 wins over an error, data
 * without either is ready. `hasData` stays true while a reload fails, so a failed state may still have data to show.
 */
export function loadStateOf(result: { notFound?: boolean, error?: string | null }, hasData: boolean): ServiceLoadState {
  if (result.notFound) return { status: 'notFound' }
  if (result.error) return { status: 'failed', reason: result.error }
  return hasData ? { status: 'ready' } : { status: 'loading' }
}

// The service with the name, loaded by the dashboard and closed again when the name changes or the view goes. A view
// that is not tied to a route (the search shows a service beside its results) gives the name itself, and its type
// as well if the view shows results of several protocols.
export function useServiceByName<S>(type: MaybeRefOrGetter<ServiceType>, serviceName: MaybeRefOrGetter<string | undefined>) {
  const { dashboard } = useDashboard()
  const result = ref<ServiceResult | null>(null)

  watch([dashboard, () => toValue(type), () => toValue(serviceName)], ([db, serviceType, name], _, onCleanup) => {
    result.value = null
    if (!name) return

    const res = db.getService(name, serviceType)
    result.value = res
    onCleanup(() => res.close())
  }, { immediate: true })

  const service = computed(() => (result.value?.service ?? undefined) as S | undefined)

  const loadState = computed(() => loadStateOf(result.value ?? {}, !!result.value?.service))

  const retry = () => result.value?.refresh()

  return { service, loadState, retry }
}

export function useService<S>(type: ServiceType) {
  const route = useRoute()

  const serviceName = computed(() => route.params.service?.toString())
  const { service, loadState, retry } = useServiceByName<S>(type, serviceName)

  // The pages that show the service itself: its view, its log as a page of its own and (HTTP) its streams.
  // Other routes with the service in the URL (a path, a topic, ...) show what they bring.
  const servicePages = ['Service', 'ServiceLog', 'ServiceStreams'].map(page => getRouteName(`${type}${page}`))
  const onServicePage = computed(() => servicePages.some(page => page.value === route.name))

  return { service, serviceName, loadState, retry, onServicePage }
}
