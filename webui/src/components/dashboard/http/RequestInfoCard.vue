<script setup lang="ts">
import { type PropType, computed } from 'vue'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { useHttpRequestLinks } from '@/composables/http-request-links'
import { describeEventOverride } from '@/composables/http-override'
import ScriptName from '../ScriptName.vue'

const prop = defineProps({
    event: { type: Object as PropType<ServiceEvent>, required: true },
})

const {format, requestDuration} = usePrettyDates()
const formatBytes = usePrettyBytes().format
const {formatStatusCode, getClassByStatusCode} = usePrettyHttp()
const eventData = computed(() => <HttpEventData>prop.event.data)

const isWebhook = computed(() => !!prop.event.traits.webhook)
const { webhookRoute, operationRoute, apiRoute, scriptLink } = useHttpRequestLinks(() => prop.event)
</script>

<template>
    <div class="card">
        <div class="card-body">
            <div class="row mb-2">
                <div class="col-10 header">
                    <p class="label">URL</p>
                    <p>
                        <span class="badge operation" :class="eventData.request.method.toLowerCase()">{{ eventData.request.method }}</span> <span class="break-anywhere">{{ eventData.request.url }}</span>
                    </p>
                </div>
                <div class="col">
                    <p class="label">Time</p>
                    <p>{{ format(event.time) }}</p>
                </div>
            </div>
            <div class="row mb-2" v-if="webhookRoute || scriptLink">
                <div class="col-8" v-if="webhookRoute">
                    <p class="label">Webhook</p>
                    <router-link :to="webhookRoute">
                        <span class="badge operation" :class="event.traits.method.toLowerCase()">{{ event.traits.method }}</span> <span class="break-anywhere">{{ event.traits.webhook }}</span>
                    </router-link>
                </div>
                <div class="col" v-if="scriptLink">
                    <p class="label">Script</p>
                    <router-link :to="scriptLink.to" class="text-truncate"><script-name :name="scriptLink.name" /></router-link>
                </div>
            </div>
            <div class="row mb-2" v-if="operationRoute || apiRoute">
                <div class="col-8" v-if="operationRoute">
                    <p class="label">Operation</p>
                    <router-link :to="operationRoute">
                        <span class="badge operation" :class="event.traits.method.toLowerCase()">{{ event.traits.method }}</span> <span class="break-anywhere">{{ event.traits.path }}</span>
                    </router-link>
                </div>
                <div class="col" v-if="apiRoute">
                    <p class="label">API</p>
                    <router-link :to="apiRoute" class="text-truncate">{{ event.traits.name }}</router-link>
                </div>
            </div>
            <div class="row mb-2">
                <div v-if="eventData.response" class="col-2">
                    <p class="label">Status</p>
                    <p>
                        <span class="badge status-code" :class="getClassByStatusCode(eventData.response.statusCode.toString())">
                            {{ formatStatusCode(eventData.response.statusCode.toString()) }}
                        </span>
                    </p>
                </div>
                <div v-else class="col-2">
                    <p class="label">Status</p>
                    <p class="text-danger">failed</p>
                </div>
                <div v-if="eventData.response" class="col-1">
                    <p class="label">Size</p>
                    <p>{{ formatBytes(eventData.response.size) }}</p>
                </div>
                <div class="col-1">
                    <p class="label">Duration</p>
                    <p>{{ requestDuration(eventData) }}</p>
                </div>
                <div class="col-2" v-if="!isWebhook">
                    <p class="label">Client IP</p>
                    <p>{{ eventData.clientIP }}</p>
                </div>
            </div>
            <div class="row mb-2" v-if="eventData.override">
                <div class="col">
                    <p class="label">Override</p>
                    <p data-testid="override">{{ describeEventOverride(eventData.override) }}</p>
                </div>
            </div>
            <div class="row mb-2" v-if="eventData.error">
                <div class="col">
                    <p class="label">Error</p>
                    <p class="text-danger break-anywhere" data-testid="error">{{ eventData.error }}</p>
                </div>
            </div>
            <div class="row" v-if="eventData.deprecated">
                <div class="col">
                    <p class="label">Warning</p>
                    <p><span class="bi bi-exclamation-triangle-fill yellow"></span> Deprecated</p>
                </div>
            </div>
        </div>
    </div>
</template>

<style scoped>
/* URLs and path templates have no spaces: without this the whole value moves below the badge */
.break-anywhere {
    word-break: break-all;
}
.badge.status-code {
    line-height: 1.4;
}
</style>