<script setup lang="ts">
import { computed } from 'vue'
import RequestSummary from './RequestSummary.vue'
import HttpEventParameters from '../HttpEventParameters.vue'
import HttpBody from '../HttpBody.vue'
import HttpResponseBody from '../HttpResponseBody.vue'
import HttpEventHeader from '../HttpEventHeader.vue'
import HttpTrace from '../HttpTrace.vue'
import LogDetailPanel from '../../log/LogDetailPanel.vue'
import LogTabs from '../../log/LogTabs.vue'
import ValidationErrors from '../../ValidationErrors.vue'
import { getRouteName } from '@/composables/dashboard'
import { useHttpEvent } from '@/composables/http-event'
import { initialRequestTab } from '@/composables/http-trace'
import { errorTabCounts } from '@/composables/validation-errors'
import type { RequestTab } from '@/composables/use-http-request-log'
import type { Neighbour, Neighbours } from '@/composables/log-selection'

const props = defineProps<{
    requestId: string
    neighbours?: Neighbours
    // the text of the button that leads back to the log, shown where the panel covers it
    back?: string
    backNarrowOnly?: boolean
}>()
defineEmits<{ close: [], neighbour: [direction: Neighbour] }>()

const { event, eventData, state, retry, operation, responseContentType } = useHttpEvent(() => props.requestId)

// Webhook calls and requests without an operation have no trace, only invalid ones have errors.
const tabs = computed<RequestTab[]>(() => {
    const result: RequestTab[] = ['Response', 'Request', 'Headers']
    if (eventData.value?.trace) {
        result.push('Trace')
    }
    if (eventData.value?.validationErrors) {
        result.push('Errors')
    }
    return result
})
// The tab belongs to the log, not to the address: once picked, the next requests open on it. A log
// that doesn't keep it leaves that to the panel, while it is open.
const pickedTab = defineModel<RequestTab>('pickedTab')
const activeTab = computed<RequestTab>(() => {
    if (pickedTab.value && tabs.value.includes(pickedTab.value)) {
        return pickedTab.value
    }
    return eventData.value ? initialRequestTab(eventData.value) : 'Response'
})

const tabCounts = computed(() => errorTabCounts(eventData.value))

const requestParameters = computed(() => eventData.value?.request.parameters?.filter(p => p.type !== 'header') ?? [])
const requestHeaders = computed(() => Object.fromEntries(
    (eventData.value?.request.parameters ?? []).filter(p => p.type === 'header').map(p => [p.name, p.raw])
))
</script>

<template>
    <log-detail-panel label="Request details" :full-view="{ name: getRouteName('httpRequest').value, params: { id: requestId } }"
        :state="state" subject="HTTP request" :has-data="!!event"
        :neighbours="neighbours" :back="back" :back-narrow-only="backNarrowOnly" @neighbour="direction => $emit('neighbour', direction)"
        @retry="retry" @close="$emit('close')">

        <template v-if="event && eventData">
            <request-summary :event="event" />

            <log-tabs :model-value="activeTab" :tabs="tabs" :counts="tabCounts" @update:model-value="tab => pickedTab = tab" />
            <div class="log-detail-content" role="tabpanel">
                <http-response-body v-if="activeTab === 'Response'" :request-id="requestId" :content-type="responseContentType" :response="eventData.response" compact />
                <template v-else-if="activeTab === 'Request'">
                    <http-event-parameters v-if="requestParameters.length > 0" :parameters="requestParameters" :operation="operation" />
                    <template v-if="eventData.request.body">
                        <p class="label mt-3">Body</p>
                        <http-body :content-type="eventData.request.contentType" :body="eventData.request.body" />
                    </template>
                    <p v-else-if="requestParameters.length === 0">The request has neither parameters nor a body.</p>
                </template>
                <http-trace v-else-if="activeTab === 'Trace'" :event="event" compact />
                <validation-errors v-else-if="activeTab === 'Errors'" :errors="eventData.validationErrors!" :total="eventData.validationErrorCount" />
                <template v-else>
                    <p class="label">Request headers</p>
                    <http-event-header :headers="requestHeaders" />
                    <template v-if="eventData.response">
                        <p class="label mt-3">Response headers</p>
                        <http-event-header :headers="eventData.response.headers ?? {}" />
                    </template>
                </template>
            </div>
        </template>
    </log-detail-panel>
</template>
