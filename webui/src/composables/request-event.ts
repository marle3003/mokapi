import { computed, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { loadStateOf } from '@/composables/service'

// A recorded event (request, message, job run, mail) by id, with its data typed by the protocol and the
// load state to tell a failed load from a missing event. Used by the full view of an event and by the
// detail panel of its log. A view that has the event already (the search lists it) gives no id and loads nothing.
export function useRequestEvent<T>(id: MaybeRefOrGetter<string | undefined>) {
    const { dashboard } = useDashboard()

    const res = shallowRef<ReturnType<typeof dashboard.value.getEvent>>()
    const event = computed(() => res.value?.event.value)

    // Like a service view: a failed reload keeps the event that is shown, the view puts the failure beside it.
    const state = computed(() => loadStateOf({ error: res.value?.error.value, notFound: res.value?.notFound.value }, !!event.value))
    const retry = () => res.value?.refresh()

    watch([dashboard, () => toValue(id)], ([db, eventId], _, onCleanup) => {
        res.value = undefined
        if (!eventId) {
            return
        }
        const r = db.getEvent(eventId)
        res.value = r
        onCleanup(() => r.close())
    }, { immediate: true })

    const data = computed(() => event.value ? event.value.data as T : undefined)

    return { event, data, state, retry }
}
