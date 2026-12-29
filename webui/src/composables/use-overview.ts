import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { formatBinaryBytes } from '@/composables/binary-bytes'
import { useDashboard } from '@/composables/dashboard'
import type { Response } from '@/composables/fetch'
import { useMetrics } from '@/composables/metrics'
import {
    groupOf, groupProblems, olderErrorCount, overviewState, problemHeading,
    protocolTiles, visibleProblems, type Problem,
} from '@/composables/overview'
import { useLiveEvents } from '@/composables/use-live-events'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useNow } from '@/composables/use-now'
import { usePrettyDates } from '@/composables/usePrettyDate'
import type { JobsResult, ServicesResult } from '@/types/dashboard'

// the newest failed events the overview groups, the most the API returns at once
export const overviewWindow = 1000

// A row of the problems table. `eventId` is the event a click or an arrow key selects.
export interface ProblemRow {
    problem: Problem
    eventId: string
}

// The state of the overview: the failed events grouped to problems, the counters of the services and
// the selected problem. `table` is the problems table, which the arrow keys scroll.
export function useOverview(activeServices: () => string[], table: Ref<HTMLElement | null>) {
    const { dashboard } = useDashboard()
    const { sum } = useMetrics()
    const now = useNow()
    const { fromNow, format, formatShort } = usePrettyDates()

    const { result, isLoading, hasData } = useLiveEvents(
        () => ({ labels: [], failed: true, page: 1, size: overviewWindow }))
    const events = computed(() => result.value?.items ?? [])
    const problems = computed(() => groupProblems(events.value))

    const services = shallowRef<ServicesResult>()
    const appMetrics = shallowRef<Response>()
    const websocketMetrics = shallowRef<Response>()
    const jobs = shallowRef<JobsResult>()
    const hasWebsocket = computed(() => activeServices().includes('websocket'))
    watch([() => dashboard.value, hasWebsocket], ([db], _, onCleanup) => {
        const sources = {
            services: db.getServices(),
            app: db.getMetrics('app'),
            websocket: hasWebsocket.value ? db.getMetrics('websocket') : undefined,
            jobs: db.getJobs(),
        }
        services.value = sources.services
        appMetrics.value = sources.app
        websocketMetrics.value = sources.websocket
        jobs.value = sources.jobs
        onCleanup(() => Object.values(sources).forEach(source => source?.close()))
    }, { immediate: true })
    const serviceList = computed(() => services.value?.services.value ?? [])
    const appData = keepLast(() => appMetrics.value?.data)
    const websocketData = keepLast(() => websocketMetrics.value?.data)
    const jobList = keepLast(() => jobs.value?.data.value)

    const appMetric = (name: string) => sum(appData.value, name)
    const tiles = computed(() => protocolTiles(activeServices(), serviceList.value, {
        runs: appMetric('app_job_run_total'),
        lastRun: latestRun(jobList.value ?? []),
    }, problems.value))

    const olderErrorTotal = computed(() => olderErrorCount(serviceList.value, websocketData.value))

    // what the overview is complete with
    const requirements = [
        requirement('problems', () => hasData.value, () => isLoading.value),
        requirement('services', () => activeServices().length === 0 || serviceList.value.length > 0,
            () => services.value?.isLoading.value),
        requirement('metrics', () => !!appData.value, () => appMetrics.value?.isLoading),
        requirement('metrics', () => !hasWebsocket.value || !!websocketData.value, () => websocketMetrics.value?.isLoading),
    ]
    const loaded = computed(() => requirements.every(r => r.arrived.value))
    // names what a request ended without, until a reload brings it
    const loadFailure = computed(() => requirements.find(r => r.failed.value)?.name)

    const state = computed(() => overviewState({
        loaded: loaded.value,
        loadFailed: loadFailure.value !== undefined,
        activeServices: activeServices(),
        problems: problems.value.length,
        requests: tiles.value.filter(t => t.type !== 'jobs').reduce((count, t) => count + t.count, 0),
        olderErrors: olderErrorTotal.value,
        jobRuns: tiles.value.find(t => t.type === 'jobs')?.count ?? 0,
    }))

    // uptime, start and memory, once the metrics are there
    const runtime = computed(() => {
        const start = appMetric('app_start_timestamp')
        // the date helpers read the clock themselves, `now` recomputes the texts while the page is open
        if (!start || !now.value) {
            return undefined
        }
        return {
            uptime: fromNow(start, true),
            since: formatShort(start),
            sinceTitle: format(start),
            memory: formatBinaryBytes(appMetric('app_memory_usage_bytes')),
        }
    })

    const expanded = ref(false)
    function toggleExpanded() {
        expanded.value = !expanded.value
    }

    const selection = useLogSelection('event', {
        ids: () => rows.value.map(row => row.eventId),
        onMoved: () => scrollSelectedRowIntoView(table.value),
    })
    const { selectedId } = selection
    const selectedEvent = computed(() => events.value.find(event => event.id === selectedId.value))
    const selectedProblem = computed(() => groupOf(problems.value, selectedId.value))

    const rows = computed<ProblemRow[]>(() => {
        // the selected row stays on screen when newer problems push it down
        const shown = expanded.value
            ? problems.value
            : problems.value.filter((problem, index) => index < visibleProblems || problem === selectedProblem.value)
        return shown.map(problem => ({
            problem,
            eventId: problem === selectedProblem.value ? selectedId.value! : problem.events[0].id,
        }))
    })

    // The problem of the selected event, to find it again when the event is no longer kept.
    let lastSelection: { id: string, key: string } | undefined
    watch([selectedId, problems], ([id]) => {
        const problem = selectedProblem.value
        if (id && problem) {
            lastSelection = { id, key: problem.key }
        } else if (id && lastSelection?.id === id) {
            const same = problems.value.find(p => p.key === lastSelection!.key)
            if (same) {
                selection.select(same.events[0].id)
            }
        }
    }, { immediate: true })

    return {
        ...selection,
        state, loaded, loadFailure,
        heading: computed(() => problemHeading(state.value, problems.value.length)),
        problems, rows, expanded, toggleExpanded, tiles, runtime, now,
        olderErrors: computed(() => state.value === 'none' && olderErrorTotal.value > 0),
        serviceCount: computed(() => serviceList.value.length),
        selectedEvent, selectedProblem,
    }
}

// A part of the data. It failed when a request ended without it, and a running reload doesn't change that: only the data does.
// `isLoading` is undefined before the request has started.
function requirement(name: string, hasArrived: () => boolean, isLoading: () => boolean | undefined) {
    const arrived = computed(hasArrived)
    // recorded by a watcher: a computed would only notice a failure if it was read before the reload starts
    const failed = ref(false)
    watch([arrived, isLoading], ([arrived, isLoading]) => {
        if (arrived) {
            failed.value = false
        } else if (isLoading === false) {
            failed.value = true
        }
    }, { immediate: true })
    return { name, arrived, failed }
}

// A failed reload leaves a source without data: the overview keeps what it already shows.
function keepLast<T>(read: () => T | null | undefined) {
    return computed<T | undefined>(previous => read() ?? previous)
}

// unix seconds of the latest run of the registered jobs
function latestRun(jobs: JobInfo[]): number | undefined {
    const latest = Math.max(0, ...jobs.map(job => job.lastRun ? Date.parse(job.lastRun.time) / 1000 : 0))
    return latest > 0 ? latest : undefined
}
