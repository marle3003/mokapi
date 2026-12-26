<script setup lang="ts">
import { computed, onUnmounted, type PropType } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import HttpOperation from './HttpOperation.vue'
import MethodButtons from './MethodButtons.vue'
import OperationLoadNotice from './OperationLoadNotice.vue'
import PinButton from '../layout/PinButton.vue'
import ServiceStatus from '../ServiceStatus.vue'
import { useDashboard } from '@/composables/dashboard'
import { httpOperationRoute, httpPathRoute } from '@/composables/breadcrumb'
import { nameSegments } from '@/composables/entry-list'
import { useOperationLoad } from '@/composables/http-operation-load'
import { pathErrors } from '@/composables/http-path'
import { usePrettyDates } from '@/composables/usePrettyDate'

// A path and its operations in one view: the buttons switch the method. The view loads the operations of
// the path once, so a switch has no loading gap. The service view decides which method is shown (`useSelectedMethod`),
// because the log on the left is filtered by it too.
const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    path: { type: Object as PropType<HttpPath>, required: true },
    // the methods of the path in the order of the buttons, and the one that is shown
    methods: { type: Array as PropType<string[]>, required: true },
    selected: { type: String },
    // where a button leads, by default the page of the method in its service. A view that shows the path inside of
    // another page (the search) leads to itself.
    methodTarget: { type: Function as PropType<(method: string) => RouteLocationRaw> },
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpOperations(props.service.name, props.path.path)
onUnmounted(() => {
    result.close()
})

const infoOf = (method: string) => props.path.operations!.find(o => o.method === method)!
const selectedInfo = computed(() => props.selected ? infoOf(props.selected) : undefined)
const { operation, state, hasData, missing, retry } = useOperationLoad(result, () => props.selected)

const route = (method: string) => props.methodTarget?.(method) ?? httpOperationRoute(props.service.name, props.path.path, method)

const { formatLastOrNever, formatLastTitle } = usePrettyDates()

const allOperationsDeprecated = computed(() => !!props.path.operations?.length && props.path.operations.every(o => o.deprecated))

const errors = computed(() => pathErrors(props.path))
</script>

<template>
    <div data-testid="http-path" class="http-path">
        <div class="path-header">
            <h1 class="path-title" data-testid="path"><template v-for="(segment, i) in nameSegments(path.path)" :key="i">{{ segment.text }}<wbr v-if="i < nameSegments(path.path).length - 1"></template></h1>
            <span v-if="allOperationsDeprecated" class="path-deprecated" data-testid="path-deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span>
            <pin-button class="path-pin" :to="httpPathRoute(service.name, path.path)" :label="path.path" />
        </div>
        <p v-if="path.summary" class="operation-summary">{{ path.summary }}</p>
        <p v-if="path.description" class="operation-description">{{ path.description }}</p>
        <service-status :errors="errors" />

        <method-buttons v-if="methods.length > 0" :operations="methods.map(infoOf)" :selected="selected" :to="route" />
        <p v-else class="path-empty">This path has no operations.</p>

        <p v-if="selectedInfo" class="method-numbers" data-testid="method-numbers">
            <span :class="selectedInfo.metrics.requests_total === 0 ? 'num-muted' : ''" data-testid="method-requests">{{ selectedInfo.metrics.requests_total }}</span> requests,
            <span :class="selectedInfo.metrics.requests_errors_total > 0 ? 'num-failure' : 'num-muted'" data-testid="method-failed">{{ selectedInfo.metrics.requests_errors_total }}</span> failed,
            last <span :class="selectedInfo.metrics.request_timestamp ? '' : 'num-muted'" :title="formatLastTitle(selectedInfo.metrics.request_timestamp)" data-testid="method-last">{{ formatLastOrNever(selectedInfo.metrics.request_timestamp) }}</span>
        </p>

        <operation-load-notice :state="state" :has-data="hasData" :missing="missing" :subject="`the operations of &quot;${path.path}&quot;`"
            :operation-name="`${selected?.toUpperCase()} ${path.path}`" @retry="retry" />
        <http-operation v-if="selected && operation" :key="selected" :service="service" :path="path" :operation="operation" @changed="result.refresh()" />
    </div>
</template>
