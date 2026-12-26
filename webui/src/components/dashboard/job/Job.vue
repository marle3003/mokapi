<script setup lang="ts">
import DetailLoadNotice from '../DetailLoadNotice.vue'
import { useRoute } from '@/router'
import { useRequestEvent } from '@/composables/request-event'
import { useBreadcrumb } from '@/composables/breadcrumb'
import JobSummary from './blocks/JobSummary.vue'
import JobLogs from './blocks/JobLogs.vue'
import JobDetails from './blocks/JobDetails.vue'
import JobTags from './blocks/JobTags.vue'

const route = useRoute()
const { event, data, state, retry } = useRequestEvent<JobExecution>(() => route.params.id as string)
useBreadcrumb(() => event.value?.traits.name ? [{ text: event.value.traits.name }] : [])
</script>

<template>
    <detail-load-notice :state="state" subject="Job" :has-data="!!event" event @retry="retry" />
    <div v-if="event && data">
        <div class="card-group">
            <div class="card">
                <div class="card-body">
                    <job-summary :event="event" :data="data" />
                </div>
            </div>
        </div>
        <div class="card-group">
            <section class="card" aria-labelledby="job-logs-title">
                <div class="card-body">
                    <h2 id="job-logs-title" class="card-title text-center">Logs</h2>
                    <job-logs :data="data" />
                </div>
            </section>
        </div>
        <div class="card-group">
            <section class="card" aria-labelledby="job-details-title">
                <div class="card-body">
                    <h2 id="job-details-title" class="card-title text-center">Details</h2>
                    <job-details :data="data" />
                </div>
            </section>
        </div>
        <div class="card-group">
            <section class="card">
                <div class="card-body">
                    <job-tags :tags="data.tags" />
                </div>
            </section>
        </div>
    </div>
</template>
