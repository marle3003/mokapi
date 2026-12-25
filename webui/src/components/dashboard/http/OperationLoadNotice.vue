<script setup lang="ts">
import type { ServiceLoadState } from '@/composables/service'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import StateMessage from '../StateMessage.vue'

// What the view of an operation says while its operations load, when loading failed (above the old
// operations, if there are any) and when the answer has no operation for the method.
// See `useOperationLoad`.
defineProps<{
    state: ServiceLoadState
    hasData: boolean
    missing: boolean
    // e.g. `the operations of "/pet"`
    subject: string
    // e.g. `GET /pet`
    operationName: string
}>()

defineEmits<{ retry: [] }>()
</script>

<template>
    <service-load-notice :state="state" :subject="subject" :has-service="hasData" @retry="$emit('retry')" />
    <state-message v-if="missing" :title="`${operationName} could not be shown`" role="alert">
        <p>The answer of Mokapi has no operation for it. The specification may have changed.</p>
        <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('retry')">Try again</button>
    </state-message>
</template>
