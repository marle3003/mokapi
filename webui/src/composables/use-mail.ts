import { computed, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { loadStateOf } from '@/composables/service'

// A mail by its message id and the load state to tell a failed load from a mail that is gone. Without a
// message id nothing is asked for. Used by the full view of a mail and by the detail panel of the mail log.
export function useMail(messageId: MaybeRefOrGetter<string | undefined>) {
    const { dashboard } = useDashboard()

    const res = shallowRef<ReturnType<typeof dashboard.value.getMail>>()
    const mail = computed(() => res.value?.mail.value ?? null)

    watch([dashboard, () => toValue(messageId)], ([db, id], _, onCleanup) => {
        if (!id) {
            res.value = undefined
            return
        }
        const r = db.getMail(id)
        res.value = r
        onCleanup(() => r.close())
    }, { immediate: true })

    const state = computed(() => loadStateOf({ error: res.value?.error.value, notFound: res.value?.notFound.value }, !!mail.value))
    const retry = () => res.value?.refresh()

    return { mail, state, retry }
}
