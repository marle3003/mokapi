import { computed, reactive, ref, watch, type Ref } from 'vue'
import { getRouteName, useDashboard } from '@/composables/dashboard'
import { useLiveEvents } from '@/composables/use-live-events'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { usePageSize } from '@/composables/paging'
import { buildTimeline, filterChains, fullViewOf, pageOfChains, scriptLabel, type TimelineFilter, type TimelineProtocol, type TimelineRow } from '@/composables/timeline'

// The newest events the Timeline loads. The API pages on the server, the chains are built here, so
// a cause that is older than this window shows as "no longer kept".
export const timelineWindow = 1000

// Where the full view of an event is, for a link.
export function fullViewLocation(event: ServiceEvent) {
    const view = fullViewOf(event)
    return view && { name: getRouteName(view.route).value, params: view.params }
}

// The state of the Timeline: the events of the window (reloaded while it is shown, with Pause), the
// chains built from them, the filter, the page of roots and the selected row.
// `table` is the table of the Timeline, which the arrow keys scroll.
export function useTimeline(table: Ref<HTMLElement | null>) {
    const filter = reactive<TimelineFilter>({ onlyChains: false, protocols: [] })
    const protocolsOpen = ref(false)
    const paging = reactive({ current: 1, size: usePageSize(25) })

    // one request for the window: the chains are built here, so there is no page to ask for
    const { result, isLoading, paused, canPause, togglePause, resume } = useLiveEvents(
        () => ({ labels: [], page: 1, size: timelineWindow }))
    const events = computed(() => result.value?.items ?? [])

    // Another filter shows other roots, so it starts on page 1. A new filter or page ends the pause.
    watch(filter, () => { paging.current = 1 }, { flush: 'sync', deep: true })
    watch([() => paging.current, () => paging.size, filter], resume, { deep: true })

    // the scripts of the events are ids of configs, shown by their file name
    const { dashboard } = useDashboard()
    const configs = ref<Config[]>([])
    watch(() => dashboard.value, (db, _, onCleanup) => {
        const res = db.getConfigs()
        const stop = watch(res.data, v => { configs.value = v ?? [] }, { immediate: true })
        onCleanup(() => { stop(); res.close() })
    }, { immediate: true })
    const scriptOf = (row: TimelineRow) => scriptLabel(row.script, configs.value)

    const chains = computed(() => filterChains(buildTimeline(events.value), filter))
    const pageOfRoots = computed(() => pageOfChains(chains.value, paging.current, paging.size))
    // the rows of the page, top to bottom
    const rows = computed(() => pageOfRoots.value.flatMap(chain => [chain.root, ...chain.effects]))

    // the number of events of the chain of each root on the page
    const chainSize = computed(() => new Map(pageOfRoots.value.map(chain => [chain.root.event.id, chain.count])))

    function toggleProtocol(protocol: TimelineProtocol) {
        const index = filter.protocols.indexOf(protocol)
        if (index < 0) {
            filter.protocols.push(protocol)
        } else {
            filter.protocols.splice(index, 1)
        }
    }

    const selection = useLogSelection('event', {
        ids: () => rows.value.map(row => row.event.id),
        popoverOpen: () => protocolsOpen.value,
        closePopover: () => { protocolsOpen.value = false },
        onMoved: () => scrollSelectedRowIntoView(table.value),
    })
    const selectedEvent = computed(() => events.value.find(event => event.id === selection.selectedId.value))

    return {
        filter, protocolsOpen, toggleProtocol,
        paging, isLoading, paused, canPause, togglePause,
        chains, pageOfRoots, rows, chainSize, scriptOf, selectedEvent,
        ...selection,
    }
}
