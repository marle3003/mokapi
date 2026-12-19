<script setup lang="ts">
import { computed, onUnmounted, type PropType, type Ref } from 'vue'
import { useRoute } from '@/router'
import HttpOperationView from './HttpOperationView.vue'
import Requests from './Requests.vue'
import { useDashboard } from '@/composables/dashboard'
import { useBreadcrumb } from '@/composables/breadcrumb.ts'

const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    path: { type: Object as PropType<HttpPath>, required: true },
    method: { type: String, required: true },
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpOperations(props.service.name, props.path.path, props.method)
const operations = result.operations as Ref<HttpOperation[] | null>
onUnmounted(() => {
    result.close()
})

const operation = computed(() => {
    if (!operations.value || operations.value.length === 0){
        return null
    }
    return operations.value[0]
})

const route = useRoute()
useBreadcrumb(() => {
  if (!props.path || !props.method) {
    return []
  }
  return [ 
    { 
        text: props.path.path,
        to: route.httpPath(props.service, props.path)
    },
    { text: props.method.toUpperCase() }
 ]
})
</script>

<template>
    <http-operation-view v-if="service && path && operation" :operation="operation" :path="path.path">
        <template #target>
            <span data-testid="path">
                <router-link :to="route.httpPath(service, path)">
                    &nbsp;{{ path.path }}
                </router-link>
            </span>
        </template>
        <requests :service-name="service.name" :path="path.path" :method="operation.method.toUpperCase()" />
    </http-operation-view>
</template>
