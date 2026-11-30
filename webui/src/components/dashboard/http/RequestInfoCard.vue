<script setup lang="ts">
import { type PropType, computed } from 'vue'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { useRoute } from 'vue-router';
import { getRouteName } from '@/composables/dashboard';

const prop = defineProps({
    event: { type: Object as PropType<ServiceEvent>, required: true },
})

const {format, duration} = usePrettyDates()
const formatBytes = usePrettyBytes().format
const {formatStatusCode, getClassByStatusCode} = usePrettyHttp()
const eventData = computed(() => <HttpEventData>prop.event.data)
const route = useRoute()

const operationRoute = computed(() => {
    if (!prop.event.traits.path || !prop.event.traits.method) {
        return undefined
    }

    const endpoint = prop.event.traits.path.substring(1).split('/')
    endpoint.push(prop.event.traits.method.toLowerCase())

    return {
        name: getRouteName('httpEndpoint').value,
        params: { service: prop.event.traits.name, endpoint: endpoint },
    }
})
const apiRoute = computed(() => {
    if (!prop.event.traits.name) {
        return undefined
    }

    return {
        name: getRouteName('httpService').value,
        params: { service: prop.event.traits.name },
        query: { refresh: route.query.refresh }
    }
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
                <div class="col-2">
                    <p class="label">Status</p>
                    <p>
                        <span class="badge status-code" :class="getClassByStatusCode(eventData.response.statusCode.toString())">
                            {{ formatStatusCode(eventData.response.statusCode.toString()) }}
                        </span>
                    </p>
                </div>
                <div class="col-1">
                    <p class="label">Size</p>
                    <p>{{ formatBytes(eventData.response.size) }}</p>
                </div>
                <div class="col-1">
                    <p class="label">Duration</p>
                    <p>{{ duration(eventData.duration) }}</p>
                </div>
                <div class="col-2">
                    <p class="label">Client IP</p>
                    <p>{{ eventData.clientIP }}</p>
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