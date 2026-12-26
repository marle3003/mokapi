<script setup lang="ts">
import { computed } from 'vue'
import dayjs from 'dayjs'
import { serviceRoute } from '@/composables/breadcrumb'
import { getRouteName } from '@/composables/dashboard'
import { bodyOf, keyOf, type Problem } from '@/composables/overview'
import { formatClock, usePrettyDates } from '@/composables/usePrettyDate'
import { fullViewLocation } from '@/composables/use-timeline'
import HttpBody from '../http/HttpBody.vue'
import FailureBox from '../log/FailureBox.vue'
import LogDetailPanel from '../log/LogDetailPanel.vue'
import ProblemBadge from './ProblemBadge.vue'

// The details of a failed event of any protocol. `event` and `problem` are missing when the
// selected event is not kept anymore.
const props = defineProps<{
    event?: ServiceEvent
    problem?: Problem
    now: number
    // the text of the button that leads back to the table, shown where the panel covers the view
    back?: string
}>()
defineEmits<{ close: [], select: [id: string] }>()

const { duration } = usePrettyDates()
const messageKey = computed(() => props.event && keyOf(props.event))
const body = computed(() => props.event && bodyOf(props.event))
const time = computed(() => props.event && dayjs(props.event.time).format('YYYY-MM-DD HH:mm:ss'))
const durationText = computed(() => {
    const ms = (props.event?.data as { duration?: number } | undefined)?.duration
    return ms === undefined ? undefined : duration(ms)
})

const serviceLink = computed(() => {
    const problem = props.problem
    if (!problem?.service) {
        return undefined
    }
    return problem.protocol === 'job' ? { name: getRouteName('jobs').value } : serviceRoute(problem.protocol, problem.service)
})
</script>

<template>
    <log-detail-panel label="Problem details" :full-view="event && fullViewLocation(event)" :back="back"
        :state="event ? { status: 'ready' } : { status: 'notFound' }" subject="Event" @close="$emit('close')">
        <template v-if="event && problem">
            <h3 class="problem-heading">
                <problem-badge :problem="problem" />
                {{ problem.title }}
            </h3>
            <failure-box :failure="problem" />
            <dl class="problem-facts">
                <div v-if="serviceLink">
                    <dt>Service</dt>
                    <dd><router-link :to="serviceLink">{{ problem.service }}</router-link></dd>
                </div>
                <div v-if="messageKey">
                    <dt>Key</dt>
                    <dd>{{ messageKey }}</dd>
                </div>
                <div>
                    <dt>Time</dt>
                    <dd>{{ time }}</dd>
                </div>
                <div v-if="durationText">
                    <dt>Duration</dt>
                    <dd>{{ durationText }}</dd>
                </div>
            </dl>
            <template v-if="body">
                <p class="problem-label">Body</p>
                <http-body :key="event.id" :content-type="body.contentType" :body="body.content" />
            </template>
            <template v-if="problem.events.length > 1">
                <p id="problem-times-label" class="problem-label mt-3">Same problem {{ problem.events.length }} times</p>
                <div class="problem-occurrences" role="group" aria-labelledby="problem-times-label">
                    <button v-for="same in problem.events" :key="same.id" type="button" class="btn btn-outline-secondary btn-compact"
                        :aria-pressed="same.id === event.id" @click="$emit('select', same.id)">
                        {{ formatClock(same.time, now) }}
                    </button>
                </div>
            </template>
        </template>
    </log-detail-panel>
</template>
