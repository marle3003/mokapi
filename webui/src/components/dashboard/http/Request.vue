<script setup lang="ts">
import { useRoute } from 'vue-router'
import RequestInfoCard from './RequestInfoCard.vue'
import HttpParameters from './HttpEventParameters.vue'
import HttpBody from './HttpBody.vue'
import HttpResponseBody from './HttpResponseBody.vue'
import HttpHeader from './HttpEventHeader.vue'
import Loading from '@/components/Loading.vue'
import Message from '@/components/Message.vue'
import { computed } from 'vue'
import Actions from '../Actions.vue'
import { useHttpEvent } from '@/composables/http-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'
import { streamFormat } from '../../../../lib/http-stream'

const route = useRoute()
const { event, eventData, isLoading, operation, responseContentType } = useHttpEvent(() => route.params.id as string)

useBreadcrumb(() => event.value ? eventBreadcrumb('http', event.value.traits, route, 'Request') : [])

// A stream's body has tabs, so it is a card of its own like the tabs of a service.
const hasStreamBody = computed(() => !!eventData.value?.response && streamFormat(responseContentType.value) !== undefined)

const hasActions = computed(() => {
    if (!eventData.value) {
        return false
    }
    return eventData.value.actions?.length > 0
})
</script>

<template>
    <div v-if="event && eventData">
        <div class="card-group">
            <request-info-card :event="event"></request-info-card>
        </div>
        <div class="card-group" v-if="hasActions">
            <section class="card" aria-labelledby="actions">
                <div class="card-body">
                    <h2 id="actions" class="card-title text-center">Event Handlers</h2>
                    <actions :actions="eventData.actions" />
                </div>
            </section>
        </div>
        <div class="card-group">
            <section class="card" aria-labelledby="request">
                <div class="card-body">
                    <h2 id="request" class="card-title text-center">Request</h2>
                    <http-parameters :parameters="eventData.request.parameters!" v-if="eventData.request.parameters" :operation="operation"></http-parameters>
                    <div  v-if="eventData.request.body">
                        <p class="label mt-4">Body</p>
                        <http-body :content-type="eventData.request.contentType" :body="eventData.request.body" ></http-body>
                    </div>
                </div>
            </section>
        </div>
        <div class="card-group">
            <section class="card" aria-labelledby="response">
                <div class="card-body">
                    <h2 id="response" class="card-title text-center">Response</h2>
                    <template v-if="eventData.response">
                        <http-header :headers="eventData.response.headers ?? {}"></http-header>
                        <p v-if="!hasStreamBody" class="label">Body</p>
                    </template>
                    <http-response-body v-if="!hasStreamBody" :request-id="event.id" :content-type="responseContentType" :response="eventData.response"></http-response-body>
                </div>
            </section>
        </div>
        <div class="card-group" v-if="hasStreamBody">
            <section class="card" aria-label="Body">
                <div class="card-body">
                    <http-response-body :request-id="event.id" :content-type="responseContentType" :response="eventData.response"></http-response-body>
                </div>
            </section>
        </div>
    </div>
    <loading v-if="!event && isLoading"></loading>
    <div v-if="!event && !isLoading">
        <message message="HTTP Request not found"></message>
    </div>
</template>

<style scoped>
.spinner-border-sm {
    --bs-spinner-width: 1.5rem;
    --bs-spinner-height: 1.5rem;
}
</style>