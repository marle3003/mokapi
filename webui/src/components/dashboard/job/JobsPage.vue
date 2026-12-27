<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import ServiceTabs from '../ServiceTabs.vue'
import StateMessage from '../StateMessage.vue'
import TwoSides from '../TwoSides.vue'
import DetailSide from '../service/DetailSide.vue'
import LogRoleScope from '../service/LogRoleScope.vue'
import JobList from './JobList.vue'
import JobsOverview from './JobsOverview.vue'
import JobView from './JobView.vue'
import Jobs from './Jobs.vue'
import { useDashboard } from '@/composables/dashboard'
import { jobSidesOf, jobsPage, jobsTabLink, type JobSides } from '@/composables/job-sides'
import { loadStateOf } from '@/composables/service'
import type { ListPosition } from '@/composables/service-sides'
import { tabHash, type ServiceTab } from '@/composables/service-tabs'
import { sitePath } from '@/composables/site-base'
import { useCoveredDetail } from '@/composables/use-covering-panel'

// The Jobs page: two sides like a service, in the frame of the Timeline (see `TwoSides`). On the left the tabs Jobs and Runs with the
// list of the jobs or the log of the runs, on the right the overview, the selected job or the selected run. The page stays mounted
// while the user moves inside it, so the list keeps its filter, its scroll position and its focus, and the log its pause.
//
// The log of the runs on the left owns the selection of a run and its panel (`LogRole`), the log in a job opens a run there.
// The panel covers the job on the right, which stays mounted behind it.
const route = useRoute()
const router = useRouter()
const frame = useTemplateRef<InstanceType<typeof TwoSides>>('frame')

const { data, error, retry, close } = useDashboard().dashboard.value.getJobs()
onUnmounted(close)

// A failed reload empties the data of the request, the page keeps the last list until the next answer.
const lastJobs = ref<JobInfo[]>()
watch(data, jobs => {
    if (jobs) {
        lastJobs.value = jobs
    }
}, { immediate: true })
const jobs = computed(() => lastJobs.value ?? [])
const loadState = computed(() => loadStateOf({ error: error.value }, lastJobs.value !== undefined))
const hasJobs = computed(() => jobs.value.length > 0)
const noJobs = computed(() => lastJobs.value !== undefined && !hasJobs.value)

const noSelection: JobSides = { tab: 'tab-jobs', detail: 'overview' }
// the address of the page, none of it for a moment when the route is on its way to another page
const sides = computed(() => jobSidesOf(route) ?? noSelection)
const hasEntry = computed(() => sides.value.entry !== undefined)
const hasRun = computed(() => sides.value.run !== undefined)
const hasSelection = computed(() => hasEntry.value || hasRun.value)

// The runs of jobs that are no longer registered stay in the event store. Without any job the page still shows them, when the
// address asks for the runs (the tab Runs, which a selected run implies). The tab Jobs shows the state `No jobs defined`.
const runsOfNoJobs = computed(() => noJobs.value && sides.value.tab === 'tab-runs')
const showSides = computed(() => hasJobs.value || runsOfNoJobs.value)
const showNoJobs = computed(() => noJobs.value && !runsOfNoJobs.value)

const tabs = computed<ServiceTab[]>(() => [{ id: 'jobs', label: 'Jobs', count: jobs.value.length }, { id: 'runs', label: 'Runs' }])
const activeTab = computed(() => tabs.value.find(tab => tabHash(tab.id) === `#${sides.value.tab}`)!)

// The job on the right. A job that isn't registered (anymore) is not found, its address stays.
const selectedJob = computed(() => jobs.value.find(job => job.id === sides.value.entry))

// The job that filters the runs on the left, as a chip. The log gets the same object as long as id and name stay the same: a new
// one would end the pause of the log at every reload of the jobs. A run of a job that isn't registered shows the runs of all jobs.
const chip = computed(() => jobs.value.find(job => job.id === sides.value.chip))
const chipId = computed(() => chip.value?.id)
const chipName = computed(() => chip.value?.name)
const chipJob = computed(() => chipId.value !== undefined && chipName.value !== undefined ? { id: chipId.value, name: chipName.value } : undefined)

// With little room the user can ask for the overview, which has no address of its own and no history step. Another selection,
// tab or run ends that.
const askedOverview = ref(false)
watch(() => [sides.value.entry, sides.value.run, sides.value.tab], () => { askedOverview.value = false })

const showJob = computed(() => hasEntry.value && !askedOverview.value)
const detailWanted = computed(() => hasEntry.value || hasRun.value || askedOverview.value)
// The log on the left owns the open run, so it stays mounted below 760 px, where the left side is hidden: it owns the panel on the
// right and the keys.
const keepList = computed(() => hasRun.value)
// the log in the job opens runs, the one on the left owns them
const detailRole = computed(() => showJob.value && selectedJob.value ? 'opener' : undefined)

// Closing the run leads back to the scroll position and the row of the job that its panel covered.
useCoveredDetail(computed(() => frame.value?.$el ?? null), computed(() => sides.value.run))

// where the list keeps its scroll position and its focus while it isn't mounted, and its filter
const position = reactive<ListPosition>({})
const filter = reactive({ text: '', onlyFailed: false })

async function back() {
    if (askedOverview.value) {
        askedOverview.value = false
    } else {
        await router.push(jobsTabLink(sides.value.tab, route.query))
    }
}
</script>

<template>
    <two-sides ref="frame" :split="showSides" :detail-wanted="detailWanted" :keep-list="keepList" list-label="Jobs and runs">
        <template v-if="loadState.status !== 'ready' || showNoJobs" #notice>
            <service-load-notice :state="loadState" subject="jobs" :has-service="lastJobs !== undefined" @retry="retry" />
            <state-message v-if="showNoJobs" title="No jobs defined">
                <p>A job is a function that a script runs on a schedule, for example to send a Kafka message every 10 seconds.</p>
                <pre><code>import { every } from 'mokapi'

export default () => {
  every('10s', () => console.log('hello'))
}</code></pre>
                <p class="no-jobs-docs">
                    <a :href="sitePath('/docs/javascript-api/mokapi/every')">mokapi.every</a>
                    <a :href="sitePath('/docs/javascript-api/mokapi/cron')">mokapi.cron</a>
                </p>
            </state-message>
        </template>

        <template v-if="showSides" #list="{ single }">
            <service-tabs :tabs="tabs" selection-key="job" label="Jobs or runs" :active="activeTab.id"
                :service-route="hasSelection ? jobsPage(route.query) : undefined" @select="askedOverview = false">
                <template v-for="tab in tabs" :key="tab.id" #[tab.id]>
                    <button v-if="single" type="button" class="overview-link" @click="askedOverview = true">
                        Overview <i class="bi bi-arrow-right" aria-hidden="true"></i>
                    </button>
                    <job-list v-if="tab.id === 'jobs'" v-model:text="filter.text" v-model:only-failed="filter.onlyFailed"
                        v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :jobs="jobs" :current="sides.entry" />
                    <log-role-scope v-else role="owner">
                        <jobs :job="chipJob" />
                    </log-role-scope>
                </template>
            </service-tabs>
        </template>

        <template v-if="showSides" #detail="{ single }">
            <detail-side :label="showJob ? 'Job' : 'Overview'" :entry-key="showJob ? sides.entry : undefined"
                :back-label="single ? activeTab.label : undefined" :log-role="detailRole" @back="back">
                <template v-if="showJob">
                    <job-view v-if="selectedJob" :key="selectedJob.id" :job="selectedJob" />
                    <state-message v-else title="Job not found">
                        <p>Its script was reloaded or removed. Pick another job from the list.</p>
                    </state-message>
                </template>
                <jobs-overview v-else :jobs="jobs" />
            </detail-side>
        </template>
    </two-sides>
</template>
