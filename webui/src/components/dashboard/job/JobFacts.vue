<script setup lang="ts">
import { computed } from 'vue'
import { jobFacts, jobStateNote } from '@/composables/job'
import { useNow } from '@/composables/use-now'
import { usePrettyDates } from '@/composables/usePrettyDate'
import JobScript from './blocks/JobScript.vue'

// What a job is: schedule, next run with its countdown, runs, script and the tags of the job, and why a finished or a cancelled job
// does not run anymore.
const props = defineProps<{ job: JobInfo }>()

const { format } = usePrettyDates()
const now = useNow()

const facts = computed(() => jobFacts(props.job, now.value, format))
const note = computed(() => jobStateNote(props.job))
</script>

<template>
    <div class="job-facts-block">
        <dl class="job-facts">
            <div>
                <dt>Schedule</dt>
                <dd>{{ facts.schedule }}</dd>
            </div>
            <div>
                <dt>Next run</dt>
                <dd>{{ facts.nextRun }}</dd>
            </div>
            <div>
                <dt>Runs</dt>
                <dd>{{ facts.runs }}</dd>
            </div>
            <div v-if="facts.script">
                <dt>Script</dt>
                <dd><job-script :file="facts.script" :file-key="job.tags.fileKey" /></dd>
            </div>
            <div v-for="tag in facts.tags" :key="tag.name">
                <dt>{{ tag.name }}</dt>
                <dd>{{ tag.value }}</dd>
            </div>
        </dl>
        <p v-if="note" class="job-state-note">{{ note }}</p>
    </div>
</template>
