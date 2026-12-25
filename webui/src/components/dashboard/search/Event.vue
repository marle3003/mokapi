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
function isKafka() {
    return props.item.params['traits.namespace'] === 'kafka'
}
function isLdap() {
    return props.item.params['traits.namespace'] === 'ldap'
}
function isMail() {
    return props.item.params['traits.namespace'] === 'mail'
}
function isLog() {
    return props.item.params['traits.type'] === 'log'
}
const route = computed(() => resultRoute(props.item))
</script>

<template>
    <component :is="!route ? 'span' : 'router-link'" :to="route" class="card-body">

        <div class="d-flex justify-content-between align-items-center small">
            <div v-if="item.time" class="text-muted">⏱ {{ format(item.time) }}</div>
            <span v-if="isKafka()" class="fw-semibold text-dark">Message received</span>
            <span v-if="isHttp() && !isLog()" class="fw-semibold text-dark">Request received</span>
            <span v-if="isMail()" class="fw-semibold text-dark">Mail received</span>
            <span v-if="isLdap()" class="fw-semibold text-dark">Search received</span>
        </div>
        
        <h6 class="mb-1 mt-1">
            <span v-if="isKafka()" class="badge me-2 text-capitalize" :class="item.params['traits.namespace']">{{ item.params['traits.namespace'] }}</span>
            <span v-if="isHttp() && !isLog()" class="badge me-2 text-uppercase operation" :class="item.params['traits.method'].toLowerCase()">{{ item.params['traits.method'] }}</span>
            <span v-if="isLdap()" class="badge me-2 text-uppercase ldap operation" :class="item.params['traits.operation']">{{ item.params['traits.operation'] }}</span>
            <span>{{ title }}</span>
        </h6>

        <div class="text-muted small mb-1">
            <span v-if="item.domain"> {{ item.domain }}</span>
            <span v-if="item.params['traits.topic']"> &middot; Topic {{ item.params['traits.topic'] }}</span>
            <span v-if="item.params['traits.namespace'] == 'kafka'"> &middot; Partition {{ item.params['traits.partition'] }}</span>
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
.http {
    background-color: var(--badge-bg-blue);
}
.ldap {
    background-color: var(--badge-bg-green);
}
.mail {
    background-color: var(--badge-bg-amber);
}
.text-capitalize {
    text-transform: capitalize;
}
</style>