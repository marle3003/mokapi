<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useRoute } from 'vue-router'
import { stayInTab } from '@/composables/dashboard-tabs'
import { failedJobCount, filterJobs, jobFailed, nextRunText } from '@/composables/job'
import { jobLink } from '@/composables/job-sides'
import { useEntryFocus } from '@/composables/use-entry-focus'
import { useNow } from '@/composables/use-now'
import { useTabs } from '@/composables/use-tabs'
import StateMessage from '../StateMessage.vue'
import TableFilter from '../TableFilter.vue'

// The jobs of the Jobs page on the left side, one line per job: name, schedule, `failed` if its last run failed, and when it runs next.
// A job is identified by its id: two jobs can have the same name. The page keeps the filter, the scroll position and the entry that
// has the focus (`v-model`), because this list is mounted again when the left side comes back.
const props = defineProps<{
    // all jobs, in the order of the API
    jobs: JobInfo[]
    // the id of the job that the right side shows
    current?: string
}>()

const text = defineModel<string>('text', { required: true })
const onlyFailed = defineModel<boolean>('onlyFailed', { required: true })
const scrollTop = defineModel<number>('scrollTop')
const focused = defineModel<string | undefined>('focused')

const route = useRoute()
const now = useNow()
// a click browses the jobs in its dashboard tab, also if another tab shows the job
const { activeId } = useTabs()

const rows = computed(() => filterJobs(props.jobs, { text: text.value, onlyFailed: onlyFailed.value }).map(job => ({
    id: job.id,
    name: job.name,
    schedule: job.schedule,
    failed: jobFailed(job),
    next: nextRunText(job, now.value),
    to: stayInTab(jobLink(job.id, route.query), activeId.value),
})))
const failedCount = computed(() => failedJobCount(props.jobs))

// The Tab key stops at the selected job, or at the first one, and the arrow keys move from there.
const tabStop = computed(() => rows.value.find(row => row.id === props.current)?.id ?? rows.value[0]?.id)

function clearFilter() {
    text.value = ''
    onlyFailed.value = false
}

const scroller = useTemplateRef<HTMLElement>('scroller')
const { onScroll, onKeydown, onFocusout } = useEntryFocus(scroller, scrollTop, focused, () => props.current)
</script>

<template>
    <section class="entry-list job-list" aria-label="Jobs">
        <div class="entry-toolbar job-toolbar">
            <table-filter v-model="text" noun="jobs" />
            <button type="button" class="only-failed" :aria-pressed="onlyFailed" @click="onlyFailed = !onlyFailed">
                Only failed
                <b :class="{ 'has-failed': failedCount > 0 }">{{ failedCount }}</b>
            </button>
        </div>

        <state-message v-if="rows.length === 0" title="Nothing matches the filter">
            <button type="button" class="btn btn-outline-secondary btn-compact" @click="clearFilter">Clear filter</button>
        </state-message>

        <div v-else ref="scroller" class="entry-scroll" @scroll="onScroll" @keydown="onKeydown" @focusout="onFocusout">
            <ul aria-label="Jobs" class="entry-rows">
                <li v-for="row in rows" :key="row.id" class="entry" :class="{ current: row.id === current }">
                    <router-link class="entry-link" :to="row.to" :data-entry="row.id"
                        :aria-current="row.id === current ? 'page' : undefined"
                        :tabindex="row.id === tabStop ? 0 : -1"
                        @focus="focused = row.id">
                        <span class="job-row-line">
                            <span class="job-row-name" :title="row.name">{{ row.name }}</span>
                            <span class="job-row-schedule">{{ row.schedule }}</span>
                        </span>
                        <span v-if="row.failed" class="entry-failed">failed</span>
                        <span class="job-row-next">{{ row.next }}</span>
                    </router-link>
                </li>
            </ul>
        </div>
    </section>
</template>
