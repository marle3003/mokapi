import { computed, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { loadStateOf } from '@/composables/service'

// An entry of an LDAP directory with the load state (loading, not found, failed). The password is masked by Mokapi.
// An empty DN is the root entry of the directory.
export function useLdapEntry(service: MaybeRefOrGetter<string>, dn: MaybeRefOrGetter<string>) {
    const { dashboard } = useDashboard()

    const res = shallowRef<ReturnType<typeof dashboard.value.getLdapEntry>>()
    const entry = computed(() => res.value?.entry.value ?? undefined)
    // Like a service view: a failed reload keeps the entry that is shown, the view puts the failure beside it.
    const state = computed(() => loadStateOf({ error: res.value?.error.value, notFound: res.value?.notFound.value }, !!entry.value))
    const retry = () => res.value?.refresh()

    watch([dashboard, () => toValue(service), () => toValue(dn)], ([db, name, entryDn], _, onCleanup) => {
        const r = db.getLdapEntry(name, entryDn)
        res.value = r
        onCleanup(() => r.close())
    }, { immediate: true })

    return { entry, state, retry }
}
