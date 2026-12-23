<script setup lang="ts">
import { type PropType, computed, ref, watch } from 'vue'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { useRoute } from 'vue-router';
import { configLabel, httpEventOperationRoute, httpServiceRoute, httpWebhookRoute } from '@/composables/breadcrumb';
import { getRouteName, useDashboard } from '@/composables/dashboard'
import { describeEventOverride } from '@/composables/http-override'
import ScriptName from '../ScriptName.vue'

const prop = defineProps({
    event: { type: Object as PropType<ServiceEvent>, required: true },
})

const {format, requestDuration} = usePrettyDates()
const formatBytes = usePrettyBytes().format
const {formatStatusCode, getClassByStatusCode} = usePrettyHttp()
const eventData = computed(() => <HttpEventData>prop.event.data)
const route = useRoute()

const isWebhook = computed(() => !!prop.event.traits.webhook)

// the file name of the script that sent the webhook, the id of its config until it is loaded
const { dashboard } = useDashboard()
const scriptLabel = ref<string>()
watch(() => eventData.value.script, (id, _, onCleanup) => {
    scriptLabel.value = undefined
    if (!id) {
        return
    }
    const { config, close } = dashboard.value.getConfig(id)
    const stop = watch(config, c => { scriptLabel.value = c ? configLabel(c.url) : undefined }, { immediate: true })
    onCleanup(() => { stop(); close() })
}, { immediate: true })

const webhookRoute = computed(() => {
    const { name, webhook, method } = prop.event.traits
    if (!webhook || !method) {
        return undefined
    }
    return httpWebhookRoute(name, webhook, method)
})
const operationRoute = computed(() => httpEventOperationRoute(prop.event.traits))
const apiRoute = computed(() => {
    if (isWebhook.value || !prop.event.traits.name) {
        return undefined
    }
    return { ...httpServiceRoute(prop.event.traits.name), query: { refresh: route.query.refresh } }
})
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
            <div class="row mb-2" v-if="webhookRoute || eventData.script">
                <div class="col-8 full-width" v-if="webhookRoute">
                    <p class="label">Webhook</p>
                    <router-link :to="webhookRoute">
                        <span class="badge operation" :class="event.traits.method.toLowerCase()">{{ event.traits.method }}</span> <span class="break-anywhere">{{ event.traits.webhook }}</span>
                    </router-link>
                </div>
                <div class="col" v-if="eventData.script">
                    <p class="label">Script</p>
                    <router-link :to="{ name: getRouteName('config').value, params: { id: eventData.script } }" class="text-truncate"><script-name :name="scriptLabel ?? eventData.script" /></router-link>
                </div>
            </div>
            <div class="row mb-2" v-if="operationRoute || apiRoute">
                <div class="col-8 full-width" v-if="operationRoute">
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