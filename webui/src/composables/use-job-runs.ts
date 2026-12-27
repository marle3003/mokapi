import { computed } from 'vue'
import { runBars, runBarsSize } from '@/composables/job'
import type { LogPause } from '@/composables/log-pause'
import { jobLogLabels, type LogJob } from '@/composables/use-job-log'
import { useLiveEvents } from '@/composables/use-live-events'
import { usePrettyDates } from '@/composables/usePrettyDate'

// The newest runs of a job for its bars, and how many runs the event store keeps of it. It is a request of its own: the log of the
// job has a page, a filter and Only failed, the bars show the last runs whatever the log shows. It stands still with the pause of the log.
export function useJobRuns(job: () => LogJob, pause: LogPause) {
    const { format } = usePrettyDates()
    const runs = useLiveEvents(() => ({ labels: jobLogLabels(job()), page: 1, size: runBarsSize }), pause)

    // a failed reload keeps what is on screen
    const answered = computed(() => runs.hasData.value && runs.result.value !== null)
    const events = computed(() => answered.value ? runs.result.value!.items : [])
    // the runs of the job that the store still holds, undefined until they are known
    const total = computed(() => answered.value ? runs.result.value!.total : undefined)
    // whether the request has come to an end, with an answer or a failure
    const settled = computed(() => answered.value || runs.error.value !== null)
    const bars = computed(() => runBars(events.value, format))

    return { events, total, settled, bars }
}
