<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { jobStatus, runTitle, scheduleLabel } from '@/composables/job'
import { formatDuration, usePrettyDates } from '@/composables/usePrettyDate'
import FailureBox from '../../log/FailureBox.vue'
import JobLogs from './JobLogs.vue'
import JobScript from './JobScript.vue'

// One run of a job: its number, the name, why it failed (once), the facts and the logs. The panel of the Jobs page, the Timeline, the
// search and the full view show the same.
const props = defineProps<{
    event: ServiceEvent
    data: JobExecution
}>()

const { format } = usePrettyDates()

const status = computed(() => jobStatus(props.data))
// The error of the job is the box above. A run that only logged with console.error has none, its status says it and the text is in the logs.
const error = computed(() => props.data.error ? { status: 'Error', reason: props.data.error.message } : undefined)

// the Timeline shows the run already
const route = useRoute()
const timelineRoute = getRouteName('timeline')
const showInTimeline = computed(() => route.name !== timelineRoute.value)
</script>

<template>
    <div class="run-content">
        <p class="job-kind">{{ runTitle(data) }}</p>
        <h2 class="job-name">{{ data.tags.name }}</h2>

        <failure-box v-if="error" :failure="error" />

        <dl class="job-facts">
            <div v-if="!error">
                <dt>Status</dt>
                <dd><span :class="`run-${status.toLowerCase()}`">{{ status }}</span></dd>
            </div>
            <div>
                <dt>Time</dt>
                <dd>{{ format(event.time) }}</dd>
            </div>
            <div>
                <dt>Duration</dt>
                <dd>{{ formatDuration(data.duration) }}</dd>
            </div>
            <div>
                <dt>Schedule</dt>
                <dd>{{ scheduleLabel(data.schedule) }}</dd>
            </div>
            <div v-if="data.tags.file">
                <dt>Script</dt>
                <dd><job-script :file="data.tags.file" :file-key="data.tags.fileKey" /></dd>
            </div>
        </dl>

        <job-logs :data="data" />

        <p v-if="showInTimeline" class="run-timeline">
            <router-link :to="{ name: timelineRoute, query: { event: event.id } }" title="Everything this run sent or called">Show in Timeline</router-link>
        </p>
    </div>
</template>
