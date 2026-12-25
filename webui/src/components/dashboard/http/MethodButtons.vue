<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { operationBadgeClass, operationTitle, type MethodOperation } from '@/composables/http-path'

// One button per method of a path or webhook. The buttons are links, so a Ctrl/Cmd or middle click opens another
// dashboard tab. The shown method stays as it is, so the history doesn't fill up with the same view.
const props = defineProps<{
    // in the order of the buttons
    operations: MethodOperation[]
    selected?: string
    to: (method: string) => RouteLocationRaw
}>()

function show(event: MouseEvent, method: string, navigate: (e: MouseEvent) => unknown) {
    if (method === props.selected) {
        event.preventDefault()
        return
    }
    navigate(event)
}
</script>

<template>
    <div class="method-buttons" role="group" aria-label="Method">
        <router-link v-for="operation in operations" :key="operation.method" :to="to(operation.method)" custom v-slot="{ href, navigate }">
            <a :href="href" role="button" class="method-button" :aria-pressed="operation.method === selected" :title="operationTitle(operation)"
                @click="show($event, operation.method, navigate)">
                <span class="badge operation" :class="operationBadgeClass(operation)">{{ operation.method.toUpperCase() }}
                    <span class="bi bi-exclamation-triangle-fill yellow" v-if="operation.deprecated"></span>
                </span>
                <span v-if="operation.status && operation.status !== 'valid'" class="method-failed num-failure" data-testid="button-invalid">invalid</span>
                <span v-if="operation.metrics && operation.metrics.requests_errors_total > 0" class="method-failed num-failure" data-testid="button-failed">{{ operation.metrics.requests_errors_total }} failed</span>
                <span v-if="operation.override" class="badge operation override ms-1">override</span>
            </a>
        </router-link>
    </div>
</template>
