<script setup lang="ts">
import { computed, useId, useTemplateRef } from 'vue'
import { notRunYet, notRunYetText, olderRunsGone } from '@/composables/job'
import { useLogPause } from '@/composables/log-pause'
import { useJobRuns } from '@/composables/use-job-runs'
import { usePrettyDates } from '@/composables/usePrettyDate'
import JobFacts from './JobFacts.vue'
import Jobs from './Jobs.vue'
import RunBars from './RunBars.vue'

// The right side of the Jobs page for a selected job: what it is, the last runs as bars and the log of its runs. The parent mounts it
// again for another job. Log and bars share the pause, a click on a bar opens the run on the right page of the log.
const props = defineProps<{ job: JobInfo }>()

const headingId = useId()
const { format } = usePrettyDates()
const pause = useLogPause()
// The same object for the same job, although every reload of the jobs brings a new `job`: a new one would end the pause of log and bars.
const jobId = computed(() => props.job.id)
const jobName = computed(() => props.job.name)
const logJob = computed(() => ({ id: jobId.value, name: jobName.value }))
const runs = useJobRuns(() => logJob.value, pause)
const log = useTemplateRef<InstanceType<typeof Jobs>>('log')

const notRun = computed(() => runs.total.value !== undefined && notRunYet(props.job, runs.total.value))
// A job that ran has a log to show. A job that didn't has one if the store kept runs from before a reload, which the answer tells.
const showRuns = computed(() => !notRun.value && (props.job.runs > 0 || runs.settled.value))
const olderGone = computed(() => olderRunsGone(runs.events.value, runs.total.value ?? 0,
    { onlyFailed: log.value?.onlyFailed ?? false, paused: pause.paused.value }))

function openBar(id: string) {
    return log.value?.openBar(runs.bars.value?.bars ?? [], id)
}
</script>

<template>
    <div class="job-view">
        <p class="job-kind">Job</p>
        <h2 class="job-name">{{ job.name }}</h2>
        <job-facts :job="job" />

        <section class="job-runs" :aria-labelledby="headingId">
            <h3 :id="headingId">Runs</h3>
            <p v-if="notRun" class="run-note">{{ notRunYetText(job, format) }}</p>
            <template v-else-if="showRuns">
                <run-bars v-if="runs.bars.value" :run-bars="runs.bars.value" @open="openBar" />
                <jobs ref="log" :job="logJob" :pause="pause" />
                <p v-if="olderGone" class="run-note job-runs-gone">Older runs are no longer kept.</p>
            </template>
        </section>
    </div>
</template>
