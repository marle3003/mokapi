<script setup lang="ts">
import { useRoute } from '@/router'

// The methods of a path as links to their operation: the badge, the marks of a deprecated or an
// invalid operation and the badge of an override.
const props = defineProps<{
    service: HttpService
    path: HttpPath
    operations: HttpOperationInfo[]
}>()

const route = useRoute()

function operationTitle(operation: HttpOperationInfo): string {
    if (operation.errors && operation.errors.length > 0) {
        return `${operation.errors.map(x => x.message).join(' ')}`
    }
    if (operation.summary) {
        return operation.summary
    }
    return ''
}

function operationCssClass(operation: HttpOperationInfo): string {
    if (operation.status === 'valid') {
        return operation.method
    }
    return 'border border-danger text-danger bg-transparent'
}
</script>

<template>
    <router-link v-for="operation in operations" :key="operation.method" @click.stop class="row-link operation-link" :to="route.httpOperation(props.service, props.path, operation)">
        <span :title="operationTitle(operation)" class="badge operation me-1" :class="operationCssClass(operation)">
            {{ operation.method.toUpperCase() }} 
            <span class="bi bi-exclamation-triangle-fill yellow" style="vertical-align: middle;" v-if="operation.deprecated"></span>
            <span class="bi bi-x-circle-fill red" style="vertical-align: middle;" v-if="operation.status !== 'valid'"></span>
        </span>
        <span v-if="operation.override" class="badge operation override me-1">override</span>
    </router-link>
</template>
