import { computed, nextTick, reactive, ref, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { stayInTab } from '@/composables/dashboard-tabs'
import { withoutJobChip } from '@/composables/job-sides'
import { pageOfBar, type RunBar } from '@/composables/job'
import { useLogRole } from '@/composables/log-role'
import type { LogPause } from '@/composables/log-pause'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useFilteredLog } from '@/composables/use-filtered-log'
import { takeOverSavedFilterAfterSelection } from '@/composables/use-opener-filter'
import { useTabs } from '@/composables/use-tabs'
import {
    defaultFilter, filterChips, filterStorageKey, fixedLabel, loadFilter, saveFilter, toEventQuery, type JobLogFilterField,
} from '@/composables/job-log-filter'

// The job that filters a log: the id of `GET /api/jobs` and the name, which the events of its runs have as traits. Two jobs
// can have the same name, the id tells them apart.
export interface LogJob {
    id: string
    name: string
}

// What a job log is told by the place it is shown in: the runs of all jobs, or of one job.
export interface JobLogProps {
    job?: LogJob
    // the pause of a view that loads more than the log (the bars of the job), see `useFilteredLog`
    pause?: LogPause
}

// The labels every run of the log has.
export function jobLogLabels(job?: LogJob): Label[] {
    return [
        { name: 'namespace', value: 'job' },
        ...(job ? [{ name: 'jobId', value: job.id }] : []),
        ...fixedLabel('jobName', { jobName: job?.name }),
    ]
}

// The state of the job log: the filter (kept in localStorage), its events (see `useFilteredLog`), the
// selected row and the job names the filter suggests. There is no API that lists all jobs, so the suggestions
// are the names of the loaded rows.
// In the frame of the Jobs page (see `LogRole`) the log on the left is filtered by the job as a chip, the log in the job has
// one line per row and opens a run in the log on the left. A job fixes the name, the filter is saved once for all jobs.
// `table` is the table of the log, which the arrow keys scroll.
export function useJobLog(table: Ref<HTMLElement | null>, placeProps: MaybeRefOrGetter<JobLogProps> = {}) {
    const props = computed(() => toValue(placeProps))
    const role = useLogRole()
    const context = computed(() => ({ jobName: props.value.job?.name }))

    const storageKey = filterStorageKey({})
    const filter = reactive(loadFilter(storageKey))
    const filters = computed(() => toEventQuery(filter, context.value))
    const editingFilter = ref<JobLogFilterField>()
    watch(filter, () => saveFilter(storageKey, filter))

    const log = useFilteredLog(() => ({
        ...filters.value,
        labels: [...jobLogLabels(props.value.job), ...(filters.value.labels ?? [])],
    }), { filtered: () => filterChips(filter, context.value).length > 0, countFailed: true, pause: props.value.pause })
    const { events } = log

    // every filter, also Only failed
    function clearFilter() {
        Object.assign(filter, defaultFilter())
    }

    const suggestions = computed(() => [...new Set(events.value.map(event => event.traits.name))].sort())

    // Only the log on the left has the chip of the job. Its way back from a run leads to the job, without one to the runs, which
    // the left side shows beside the run anyway unless there is little room.
    const owner = role === 'owner'
    const entry = computed(() => owner && props.value.job ? `Job: ${props.value.job.name}` : undefined)
    const back = computed(() => entry.value ? props.value.job!.name : 'Runs')
    const backNarrowOnly = computed(() => owner && !entry.value)
    const route = useRoute()
    const router = useRouter()
    // The step is replaced, so Back leads to where the user came from. The log stays mounted, with the run next to it.
    const removeEntry = () => router.replace(stayInTab(withoutJobChip(route.query, route.hash), useTabs().activeId.value))

    takeOverSavedFilterAfterSelection('job', filter, () => loadFilter(storageKey))
    const selection = useLogSelection('job', {
        ids: () => events.value.map(x => x.id),
        popoverOpen: () => editingFilter.value !== undefined,
        closePopover: () => { editingFilter.value = undefined },
        onMoved: () => scrollSelectedRowIntoView(table.value),
        page: () => log.paging.current,
    })

    // A bar of the job opens its run on the left, on the page that holds it. If the run didn't fail, the log can't show it
    // with Only failed, which is switched off for it. The log on the left reads the saved filter, so it has to be saved first.
    async function openBar(bars: RunBar[], id: string) {
        if (bars.find(bar => bar.id === id)?.status !== 'Error') {
            filter.failed = false
        }
        await nextTick()
        return selection.openAsStep(id, pageOfBar(bars, id, { onlyFailed: filter.failed, size: log.paging.size }))
    }

    return {
        context, filter, editingFilter, clearFilter,
        ...log,
        suggestions,
        entry, removeEntry, back, backNarrowOnly, oneLine: role === 'opener',
        ...selection,
        openBar,
    }
}
