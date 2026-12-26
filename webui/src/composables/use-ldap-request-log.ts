import { computed, reactive, ref, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useFilteredLog } from '@/composables/use-filtered-log'
import { useServiceList } from '@/composables/use-service-list'
import {
    defaultFilter, filterChips, fixedLabel, filterStorageKey, loadFilter, saveFilter, toEventQuery,
    type LdapRequestFilterField, type LdapRequestFilterContext,
} from '@/composables/ldap-request-filter'

// What an LDAP request log is told by the place it is shown in: all LDAP services or one service.
export interface LdapRequestLogProps {
    service?: { name: string }
}

function ldapRequestLogContext(props: LdapRequestLogProps): LdapRequestFilterContext {
    return { serviceName: props.service?.name }
}

// The labels every request of the log has: what the place of the log fixes.
export function ldapRequestLogLabels(props: LdapRequestLogProps): Label[] {
    return [
        { name: 'namespace', value: 'ldap' },
        ...fixedLabel('serviceName', ldapRequestLogContext(props)),
    ]
}

// The state of an LDAP request log: the filter of its place (kept in localStorage), its events (see
// `useFilteredLog`), the selected row and the services the filter suggests.
// `table` is the table of the log, which the arrow keys scroll. The place may change while the log stays mounted: the
// filter then stays and is saved under the new key, the saved filter of that key is not loaded.
export function useLdapRequestLog(placeProps: MaybeRefOrGetter<LdapRequestLogProps>, table: Ref<HTMLElement | null>) {
    const props = computed(() => toValue(placeProps))
    const context = computed(() => ldapRequestLogContext(props.value))

    const storageKey = computed(() => filterStorageKey(context.value))
    const filter = reactive(loadFilter(storageKey.value))
    const filters = computed(() => toEventQuery(filter, context.value))
    const editingFilter = ref<LdapRequestFilterField>()
    watch([storageKey, filter], () => saveFilter(storageKey.value, filter))

    const log = useFilteredLog(() => ({
        ...filters.value,
        labels: [...ldapRequestLogLabels(props.value), ...(filters.value.labels ?? [])],
    }), { filtered: () => filterChips(filter, context.value).length > 0, countFailed: true })
    const { events } = log

    // every filter, also Only failed
    function clearFilter() {
        Object.assign(filter, defaultFilter())
    }

    const services = useServiceList('ldap', !props.value.service)
    const serviceNames = computed(() => props.value.service ? [props.value.service.name] : services.value.map(s => s.name))

    const selection = useLogSelection('request', {
        ids: () => events.value.map(x => x.id),
        popoverOpen: () => editingFilter.value !== undefined,
        closePopover: () => { editingFilter.value = undefined },
        onMoved: () => scrollSelectedRowIntoView(table.value),
        page: () => log.paging.current,
    })

    return {
        context, filter, editingFilter, clearFilter,
        ...log,
        serviceNames,
        ...selection,
    }
}
