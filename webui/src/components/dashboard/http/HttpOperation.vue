<script setup lang="ts">
import HttpOperationView from './HttpOperationView.vue'
import Requests from './Requests.vue'
import HttpOverrideCard from './HttpOverrideCard.vue'

// The operation a path view shows. The path view loads the operations once and mounts this view per
// method, so everything below it (dialogs, editors, validation results, the log) belongs to its method.
defineProps<{
    service: HttpService
    path: HttpPath
    operation: HttpOperation
}>()

defineEmits<{ changed: [] }>()
</script>

<template>
    <http-operation-view :operation="operation" :path="path.path">
        <http-override-card :service-name="service.name" :path="path.path" :operation="operation" @changed="$emit('changed')" />
        <requests :service-name="service.name" :path="path.path" :method="operation.method.toUpperCase()" :heading="`Requests for ${operation.method.toUpperCase()}`" />
    </http-operation-view>
</template>
