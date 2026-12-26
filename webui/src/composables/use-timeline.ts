import { computed, nextTick, reactive, ref, shallowRef, watch, type Ref } from 'vue'
import { useRouter } from 'vue-router'
import { getRouteName, useDashboard } from '@/composables/dashboard'
import { useConnection } from '@/composables/connection'
import { useLiveEvents } from '@/composables/use-live-events'
import { loadFailureText, logState, type LogState } from '@/composables/use-filtered-log'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { usePageSize } from '@/composables/paging'
import {
    buildTimeline, chainEvents, chainOf, countFailedChains, defaultEvent, filterChains, fullViewOf, pageOfChains, scriptLabel,
    type TimelineFilter, type TimelineProtocol, type TimelineRow,
} from '@/composables/timeline'

// The newest events the Timeline loads. The API pages on the server, the chains are built here, so
// a cause that is older than this window shows as "no longer kept".
export const timelineWindow = 1000

// Where the full view of an event is, for a link.
export function fullViewLocation(event: ServiceEvent) {
    const view = fullViewOf(event)
    return view && { name: getRouteName(view.route).value, params: view.params }
}

// The state of the Timeline: the events of the window (reloaded while it is shown, with Pause), the
// chains built from them, the filter, the page of chains and the selected event.
// `table` is the table of the list of chains, which the selected entry is scrolled into view in.
//
// Everything is in memory, so a filter or another page asks for nothing and the pause stays. The selection
// is one event of one chain: the chain is shown whole on the right, whatever the filter and the page say.
export function useTimeline(table: Ref<HTMLElement | null>) {
    const filter = reactive<TimelineFilter>({ onlyFailed: false, withEffects: false, protocols: [] })
    const protocolsOpen = ref(false)
    const paging = reactive({ current: 1, size: usePageSize(25) })

    // one request for the window: the chains are built here, so there is no page to ask for
    const { result, hasData, error, retry, paused, canPause, togglePause } = useLiveEvents(
        () => ({ labels: [], page: 1, size: timelineWindow }))

    // The answer on screen. A new request (Resume) starts without data and a failed one has none, the chains stay until
    // a new answer is there, with the page, the scroll position and the chain on the right.
    const shown = shallowRef<ServiceEventPage>()
    // (a request without an answer has an empty page, only `hasData` says that events arrived)
    watch([result, hasData], ([answer, arrived]) => {
        if (answer && arrived) {
            shown.value = answer
        }
    }, { immediate: true })
    const events = computed(() => shown.value?.items ?? [])
    const loaded = computed(() => shown.value !== undefined)

    // Another filter or page size shows other chains, so it starts on page 1. It doesn't end the pause: nothing is asked for.
    watch([filter, () => paging.size], () => { paging.current = 1 }, { flush: 'sync', deep: true })

    // the scripts of the events are ids of configs, shown by their file name
    const { dashboard } = useDashboard()
    const configs = ref<Config[]>([])
    watch(() => dashboard.value, (db, _, onCleanup) => {
        const res = db.getConfigs()
        const stop = watch(res.data, v => { configs.value = v ?? [] }, { immediate: true })
        onCleanup(() => { stop(); res.close() })
    }, { immediate: true })
    const scriptOf = (row: TimelineRow) => scriptLabel(row.script, configs.value)

    const allChains = computed(() => buildTimeline(events.value))
    // the chains that the filter leaves, over all pages
    const chains = computed(() => filterChains(allChains.value, filter))
    const pageOfRoots = computed(() => pageOfChains(chains.value, paging.current, paging.size))
    // fewer chains after a live update can leave the page behind the last one
    const lastPage = computed(() => Math.max(1, Math.ceil(chains.value.length / paging.size)))
    watch(lastPage, last => { paging.current = Math.min(paging.current, last) }, { flush: 'sync' })
    const failedCount = computed(() => loaded.value ? countFailedChains(allChains.value, filter) : undefined)

    // what the list of chains has to say: a chain filter that has no match is told apart from no events at all
    const loadFailure = computed(() => loaded.value || !error.value ? null : loadFailureText(error.value))
    const state = computed<LogState>(() => {
        const anyChain = allChains.value.length > 0
        return logState(loadFailure.value !== null, loaded.value ? {
            total: chains.value.length,
            failedOnly: anyChain && filter.onlyFailed && !filter.withEffects && filter.protocols.length === 0,
            filtered: anyChain && (filter.withEffects || filter.protocols.length > 0),
        } : undefined)
    })
    // a reload that fails keeps the chains. While the connection is lost the banner explains it.
    const { isConnected } = useConnection()
    const reloadFailure = computed(() => loaded.value && error.value && isConnected.value ? loadFailureText(error.value) : null)

    function toggleProtocol(protocol: TimelineProtocol) {
        const index = filter.protocols.indexOf(protocol)
        if (index < 0) {
            filter.protocols.push(protocol)
        } else {
            filter.protocols.splice(index, 1)
        }
    }

    function clearFilter() {
        Object.assign(filter, { onlyFailed: false, withEffects: false, protocols: [] })
    }

    // the filter in the form that `EventLog` offers for "Only failed"
    const failedFilter = {
        get failed() { return filter.onlyFailed },
        set failed(failed: boolean) { filter.onlyFailed = failed },
    }

    // One id per chain over all pages: the selected event for the chain that is open, the default event for the others.
    // The chain that is open may be hidden by a filter, then it has no id, Newer and Older have nothing to go to and an
    // arrow key selects the first chain.
    const ids = () => chains.value.map(chain => chain === selectedChain.value ? selectedId.value! : defaultEvent(chain).event.id)

    // A step (an arrow key, Newer, Older) goes on to the page of the next chain. The address changes after the step has
    // called us, so the page follows once it has.
    const router = useRouter()
    const onMoved = () => {
        const stop = router.afterEach(() => { stop(); showSelectedChain() })
    }
    const selection = useLogSelection('event', {
        ids,
        popoverOpen: () => protocolsOpen.value,
        closePopover: () => { protocolsOpen.value = false },
        onMoved,
    })
    const { selectedId } = selection

    const selectedChain = computed(() => selectedId.value ? chainOf(allChains.value, selectedId.value) : undefined)
    const selectedEvent = computed(() => selectedChain.value
        && chainEvents(selectedChain.value).find(row => row.event.id === selectedId.value)?.event)
    // the entry of the list that is marked: the root of the selected chain, not the event that is selected
    const markedId = computed(() => selectedChain.value && chains.value.includes(selectedChain.value)
        ? selectedChain.value.root.event.id : undefined)

    // the entry of the list that an event belongs to, which has the focus again when the chain is closed
    const rootIdOf = (eventId: string) => chainOf(allChains.value, eventId)?.root.event.id

    // A click on a chain selects its default event, also if the chain is already open.
    function onChainClick(e: MouseEvent, rootId: string) {
        const chain = chains.value.find(c => c.root.event.id === rootId)
        return chain && selection.onRowClick(e, defaultEvent(chain).event.id)
    }

    // The page of the selected chain and its entry in view. Only a step and a direct link do it. A click on another event
    // of the open chain, a live update and a filter leave the page to the user.
    async function showSelectedChain() {
        if (!selectedChain.value || !chains.value.includes(selectedChain.value)) {
            return
        }
        paging.current = Math.floor(chains.value.indexOf(selectedChain.value) / paging.size) + 1
        await nextTick()
        scrollSelectedRowIntoView(table.value)
    }
    // the direct link is shown once, when the chains are there
    let linkShown = false
    watch(loaded, ready => {
        if (ready && !linkShown) {
            linkShown = true
            showSelectedChain()
        }
    }, { immediate: true, flush: 'post' })

    return {
        filter, failedFilter, protocolsOpen, toggleProtocol, clearFilter,
        paging, paused, canPause, togglePause,
        state, loadFailure, reloadFailure, retry, failedCount,
        chains, pageOfRoots, result: computed(() => loaded.value ? { total: chains.value.length } : null),
        scriptOf, selectedChain, selectedEvent, markedId, rootIdOf, onChainClick,
        ...selection,
    }
}

export type Timeline = ReturnType<typeof useTimeline>
