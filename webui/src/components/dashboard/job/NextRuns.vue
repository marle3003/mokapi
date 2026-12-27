<script setup lang="ts">
import { computed, useId } from 'vue'
import { useRoute } from 'vue-router'
import { jobLink } from '@/composables/job-sides'
import { nextRuns, nextRunText } from '@/composables/job'
import { useNow } from '@/composables/use-now'
import { formatClock } from '@/composables/usePrettyDate'

// The jobs that run next, in the overview of the Jobs page. A click opens the job.
const props = defineProps<{ jobs: JobInfo[] }>()

const headingId = useId()
const route = useRoute()
const now = useNow()

const rows = computed(() => nextRuns(props.jobs).map(job => ({
    id: job.id,
    name: job.name,
    schedule: job.schedule,
    time: formatClock(job.nextRun!, now.value),
    countdown: nextRunText(job, now.value),
    to: jobLink(job.id, route.query),
})))
</script>

<template>
    <section class="next-runs" :aria-labelledby="headingId">
        <h2 :id="headingId" class="job-page-heading">Next runs</h2>
        <ul v-if="rows.length > 0" class="next-runs-list" :aria-labelledby="headingId">
            <li v-for="row in rows" :key="row.id">
                <router-link :to="row.to" class="next-run">
                    <span class="next-run-time">{{ row.time }}</span>
                    <span class="next-run-job">
                        <span class="next-run-name" :title="row.name">{{ row.name }}</span>
                        <span class="next-run-schedule">{{ row.schedule }}</span>
                    </span>
                    <span class="next-run-countdown">{{ row.countdown }}</span>
                </router-link>
            </li>
        </ul>
        <p v-else class="run-note">Nothing is scheduled.</p>
    </section>
</template>
