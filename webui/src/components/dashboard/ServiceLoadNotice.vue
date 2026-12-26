<script setup lang="ts">
import { computed } from 'vue'
import type { ServiceLoadState } from '@/composables/service'
import StateMessage from './StateMessage.vue'

// What a service view says while its service is not there (yet), or when the latest request failed.
// Not when the connection to Mokapi is lost: the banner of the dashboard explains that, the old data stays.
const props = defineProps<{
    state: ServiceLoadState
    serviceName?: string
    // a failed reload keeps the old service on screen, the notice then sits above it
    hasService?: boolean
    // facts that are no old data follow the notice (e.g. the facts of an event beside its failed content): it is
    // left aligned beside a bar like above old data, without saying that what follows is old
    compact?: boolean
    // what else is loaded than the service itself, e.g. `the operations of "/pet"`
    subject?: string
}>()

defineEmits<{ retry: [] }>()

const loading = computed(() => `Loading ${props.subject ?? 'service'}...`)
const failedTitle = computed(() => props.subject
    ? `${props.subject.charAt(0).toUpperCase()}${props.subject.slice(1)} could not be loaded`
    : `Service "${props.serviceName}" could not be loaded`)
const oldData = computed(() => props.subject ? 'What is shown below is the data of the last successful load.' : 'The service below shows the data of the last successful load.')
</script>

<template>
    <p v-if="state.status === 'loading'" class="service-loading" role="status">{{ loading }}</p>

    <state-message v-else-if="state.status === 'notFound'" :title="`Service &quot;${serviceName}&quot; not found`">
        <p>Mokapi has no service with this name. It may have been removed or renamed.</p>
    </state-message>

    <state-message v-else-if="state.status === 'failed'" :title="failedTitle"
        role="alert" class="service-failed" :class="{ 'with-service': hasService || compact }">
        <p>{{ state.reason }}</p>
        <p v-if="hasService">{{ oldData }}</p>
        <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('retry')">Try again</button>
    </state-message>
</template>

<style scoped>
/* the dashboard loads the service again for every sub tab, so the text only shows if it takes a moment */
.service-loading {
    margin: 0;
    padding: 1rem 0;
    color: var(--layout-text-subtle);
    opacity: 0;
    animation: service-loading-appear 0s .4s forwards;
}
@keyframes service-loading-appear {
    to { opacity: 1; }
}
.service-failed :deep(h3) {
    color: var(--layout-status-error);
}
/* above the old data: a notice, not the whole view */
.service-failed.with-service {
    margin-bottom: 1rem;
    padding: 0 0 0 .75rem;
    text-align: left;
    border-left: 3px solid var(--layout-status-error);
}
.service-failed.with-service :deep(p) {
    margin-bottom: .25rem;
}
.service-failed.with-service :deep(button) {
    margin-top: .25rem;
}
</style>
