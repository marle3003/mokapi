<script setup lang="ts">
import { useRoute } from 'vue-router'
import RequestInfoCard from './RequestInfoCard.vue'
import HttpParameters from './HttpEventParameters.vue'
import HttpBody from './HttpBody.vue'
import HttpResponseBody from './HttpResponseBody.vue'
import HttpHeader from './HttpEventHeader.vue'
import Loading from '@/components/Loading.vue'
import DetailNotFound from '../DetailNotFound.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import DetailSection from '../DetailSection.vue'
import { computed } from 'vue'
import HttpTrace from './HttpTrace.vue'
import { useHttpEvent } from '@/composables/http-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'
import { streamFormat } from '../../../../lib/http-stream'

const route = useRoute()
const { event, eventData, state, retry, operation, responseContentType } = useHttpEvent(() => route.params.id as string)

useBreadcrumb(() => event.value ? eventBreadcrumb('http', event.value.traits, route, 'Request') : [])

// A stream's body has tabs, so it is a part of its own like the tabs of a service.
const hasStreamBody = computed(() => !!eventData.value?.response && streamFormat(responseContentType.value) !== undefined)
const hasRequestContent = computed(() => !!eventData.value?.request.parameters || !!eventData.value?.request.body)

</script>

<template>
    <service-load-notice v-if="state.status === 'failed'" :state="state" subject="HTTP request" :has-service="!!event" @retry="retry" />
    <div v-if="event && eventData">
        <request-info-card :event="event"></request-info-card>
        <detail-section v-if="eventData.trace" title="Trace">
            <http-trace :event="event" />
        </detail-section>
        <detail-section title="Request" :empty="hasRequestContent ? undefined : 'This request has no parameters and no body.'">
            <http-parameters :parameters="eventData.request.parameters!" v-if="eventData.request.parameters" :operation="operation"></http-parameters>
            <div v-if="eventData.request.body">
                <p class="label mt-3">Body</p>
                <http-body :content-type="eventData.request.contentType" :body="eventData.request.body" ></http-body>
            </div>
        </detail-section>
        <detail-section title="Response">
            <template v-if="eventData.response">
                <http-header :headers="eventData.response.headers ?? {}"></http-header>
                <p v-if="!hasStreamBody" class="label mt-3">Body</p>
            </template>
            <http-response-body v-if="!hasStreamBody" :request-id="event.id" :content-type="responseContentType" :response="eventData.response"></http-response-body>
        </detail-section>
        <detail-section v-if="hasStreamBody" title="Body">
            <http-response-body :request-id="event.id" :content-type="responseContentType" :response="eventData.response"></http-response-body>
        </detail-section>
    </div>
    <loading v-if="state.status === 'loading'"></loading>
    <detail-not-found v-if="state.status === 'notFound'" subject="HTTP Request" event />
</template>

<style scoped>
.spinner-border-sm {
    --bs-spinner-width: 1.5rem;
    --bs-spinner-height: 1.5rem;
}
</style>