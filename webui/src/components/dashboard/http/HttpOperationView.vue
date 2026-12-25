<script setup lang="ts">
import { computed, useId } from 'vue'
import HttpParameters from './request/HttpParameters.vue'
import HttpRequestCard from './request/HttpRequestCard.vue'
import HttpSecurity from './request/HttpSecurity.vue'
import HttpResponseCard from './response/HttpResponseCard.vue'
import { useMarkdown } from '@/composables/markdown'

// The operation of a path or of a webhook: what it is (summary, description, operation ID, deprecated
// mark and override badge), its parameters, security, request body and response (side by side). `path` only serves to derive the example
// path parameters, a webhook has none. The slots hold what differs: where a webhook belongs to
// (`target`) and the requests or calls of the operation (default).
const props = defineProps<{
    operation: HttpOperation
    path: string
}>()

const parametersId = useId()
const securityId = useId()
const description = computed(() => useMarkdown(props.operation.description || '').content)
</script>

<template>
    <div data-testid="http-operation" class="operation-view">
        <div v-if="$slots.target" class="path-header">
            <span class="badge operation" :class="operation.method" data-testid="operation">{{ operation.method.toUpperCase() }}</span>
            <slot name="target" />
        </div>
        <p v-if="operation.summary" class="operation-summary" data-testid="summary">{{ operation.summary }}</p>
        <div v-if="operation.description" class="operation-description" data-testid="description" v-html="description"></div>
        <p v-if="operation.operationId || operation.deprecated || operation.override" class="operation-meta">
            <span v-if="operation.operationId">Operation ID <code data-testid="operation-id">{{ operation.operationId }}</code></span>
            <span v-if="operation.deprecated" data-testid="warning"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span>
            <span v-if="operation.override" class="badge operation override" data-testid="override-badge">override</span>
        </p>
        <section class="io-block" :aria-labelledby="parametersId">
            <h2 :id="parametersId" class="io-heading">Parameters</h2>
            <http-parameters v-if="operation.parameters?.length" :parameters="operation.parameters" />
            <p v-else class="io-note">This method has no parameters.</p>
        </section>
        <section v-if="operation.security?.length" class="io-block" :aria-labelledby="securityId">
            <h2 :id="securityId" class="io-heading">Security</h2>
            <http-security :security="operation.security" />
        </section>
        <div class="io-grid">
            <http-request-card :operation="operation" :path="path" />
            <http-response-card :operation="operation" :path="path" />
        </div>
        <slot />
    </div>
</template>
