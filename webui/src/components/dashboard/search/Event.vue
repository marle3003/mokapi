<script setup lang="ts">
import { usePrettyDates } from '@/composables/usePrettyDate';
import { usePrettyText } from '@/composables/usePrettyText';
import { computed } from 'vue';
import { resultRoute } from '@/composables/search-result';

const props = defineProps<{
    item: SearchItem
}>()

const { adaptiveTruncate } = usePrettyText()
const { format } = usePrettyDates()

const title = computed(() => {
    const title = props.item.title
    return adaptiveTruncate(title)
})

function isHttp() {
    return props.item.params['traits.namespace'] === 'http'
}
// Kafka, MQTT and Websocket show their protocol as badge, the other namespaces have their own badge
const brokers: { [namespace: string]: string } = { kafka: 'Kafka', mqtt: 'MQTT', websocket: 'Websocket' }
const broker = computed(() => brokers[props.item.params['traits.namespace']])
function isLdap() {
    return props.item.params['traits.namespace'] === 'ldap'
}
function isLog() {
    return props.item.params['traits.type'] === 'log'
}
const route = computed(() => resultRoute(props.item))

// What happened to the mock: the event is the message, request or connection it logged
const label = computed(() => {
    const { 'traits.namespace': namespace, 'traits.type': type } = props.item.params
    switch (namespace) {
        case 'http': return isLog() ? undefined : 'Request received'
        case 'kafka': return type === 'request' ? 'Request received' : 'Message received'
        case 'mqtt': return type === 'request' ? 'Request received' : 'Message'
        case 'websocket': return type === 'message' ? 'Message' : 'Connection'
        case 'mail': return 'Mail received'
        case 'ldap': return 'Search received'
        default: return undefined
    }
})
</script>

<template>
    <component :is="!route ? 'span' : 'router-link'" :to="route" class="card-body">

        <div class="d-flex justify-content-between align-items-center small">
            <div v-if="item.time" class="text-muted">⏱ {{ format(item.time) }}</div>
            <span v-if="label" class="fw-semibold">{{ label }}</span>
        </div>
        
        <h6 class="mb-1 mt-1">
            <span v-if="broker" class="badge me-2" :class="item.params['traits.namespace']">{{ broker }}</span>
            <span v-if="isHttp() && !isLog()" class="badge me-2 text-uppercase operation" :class="item.params['traits.method'].toLowerCase()">{{ item.params['traits.method'] }}</span>
            <span v-if="isLdap()" class="badge me-2 text-uppercase ldap operation" :class="item.params['traits.operation']">{{ item.params['traits.operation'] }}</span>
            <span>{{ title }}</span>
        </h6>

        <div class="text-muted small mb-1">
            <span v-if="item.domain"> {{ item.domain }}</span>
            <span v-if="item.params['traits.topic']"> &middot; Topic {{ item.params['traits.topic'] }}</span>
            <span v-if="item.params['traits.namespace'] == 'kafka' && item.params['traits.partition']"> &middot; Partition {{ item.params['traits.partition'] }}</span>
            <span v-if="isLdap() && item.params['baseDn']"> &middot; {{ item.params['baseDn'] }}</span>
            <span v-if="isLog()"> &middot; Log</span>
            <span v-else> &middot; {{ item.type }}</span>
        </div>

        <p class="small mb-0" v-html="item.fragments?.join(' ... ')"></p>

    </component>
</template>

<style scoped>
.bg-purple, .kafka {
    background-color: var(--badge-bg-purple);
}
.mqtt {
    background-color: var(--badge-bg-teal);
}
.websocket {
    background-color: var(--badge-bg-olive);
}
.http {
    background-color: var(--badge-bg-blue);
}
.ldap {
    background-color: var(--badge-bg-green);
}
.mail {
    background-color: var(--badge-bg-amber);
}
</style>