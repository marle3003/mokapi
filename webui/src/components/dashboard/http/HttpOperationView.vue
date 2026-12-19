<script setup lang="ts">
import { computed } from 'vue'
import HttpRequestCard from './request/HttpRequestCard.vue'
import HttpResponseCard from './response/HttpResponseCard.vue'
import ServiceStatus from '../ServiceStatus.vue'
import { useMarkdown } from '@/composables/markdown'

// The operation of a path or of a webhook. `path` only serves to derive the example path
// parameters, a webhook has none. The slots hold what differs: where the operation belongs to
// (`target`) and the requests or calls of it (default).
const props = defineProps<{
    operation: HttpOperation
    path: string
}>()

const description = computed(() => useMarkdown(props.operation.description || '').content)
</script>

<template>
    <div data-testid="http-operation">
        <div class="card-group">
            <div class="card">
                <div class="card-body">
                    <div class="row mb-3">
                        <div class="col-8 header">
                            <p id="operation" class="label">Operation</p>
                            <p aria-labelledby="operation">
                                <span class="bi bi-exclamation-triangle-fill yellow pe-2" style="vertical-align: middle;" v-if="operation.deprecated"></span>
                                <span class="badge operation" :class="operation.method" data-testid="operation">{{ operation.method.toUpperCase() }}</span>
                                <slot name="target" />
                            </p>
                        </div>
                        <div class="col text-end">
                            <span class="badge bg-secondary" aria-label="Type of API" data-testid="type">HTTP</span>
                        </div>
                    </div>
                    <div v-if="operation.operationId || operation.deprecated" class="row">
                        <div class="col">
                            <p id="operation-id" class="label">Operation ID</p>
                            <p aria-labelledby="operation-id">{{ operation.operationId }}</p> 
                        </div>
                        <div class="col" v-if="operation.deprecated">
                            <p class="label">Warning</p>
                            <p data-testid="warning">Deprecated</p>
                        </div>
                        
                    </div>
                    <div class="row" v-if="operation.summary">
                        <p id="summary" class="label">Summary</p>
                        <p aria-labelledby="summary">{{ operation.summary }}</p>
                    </div>
                    <div class="row" v-if="operation.description">
                        <p id="operation-description" class="label">Description</p>
                        <div aria-labelledby="operation-description" v-html="description"></div>
                    </div>
                    <div class="row" v-if="operation.status !== 'valid'">
                        <div class="col">
                            <p id="status" class="label">Status</p>
                            <div aria-labelledby="status" class="status">{{ operation.status }}</div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
        <div class="card-group" v-if="operation.status !== 'valid'">
            <service-status :errors="operation.errors" />
        </div>
        <div class="card-group">
            <http-request-card :operation="operation" :path="path" />
        </div>
        <div class="card-group">
            <http-response-card :operation="operation" :path="path" />
        </div>
        <div class="card-group">
            <slot />
        </div>
    </div>
</template>
