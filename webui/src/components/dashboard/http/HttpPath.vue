<script setup lang="ts">
import { computed, onUnmounted, type PropType } from 'vue'
import HttpOperation from './HttpOperation.vue'
import OperationLoadNotice from './OperationLoadNotice.vue'
import ServiceStatus from '../ServiceStatus.vue'
import { useDashboard } from '@/composables/dashboard'
import { httpOperationRoute, useBreadcrumb } from '@/composables/breadcrumb'
import { operationBadgeClass, operationTitle, useSelectedMethod } from '@/composables/http-path'
import { useOperationLoad } from '@/composables/http-operation-load'
import { usePrettyDates } from '@/composables/usePrettyDate'

// A path and its operations in one view: the buttons switch the method, which the URL shows. The
// view loads the operations of the path once, so a switch has no loading gap.
const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    path: { type: Object as PropType<HttpPath>, required: true },
    // the method of the URL, none for the URL of the path
    method: { type: String },
})

const { dashboard } = useDashboard()
const result = dashboard.value.getHttpOperations(props.service.name, props.path.path)
onUnmounted(() => {
    result.close()
})

const { methods, selected } = useSelectedMethod(() => props.path.operations, () => props.method)
const infoOf = (method: string) => props.path.operations!.find(o => o.method === method)!
const selectedInfo = computed(() => selected.value ? infoOf(selected.value) : undefined)
const { operation, state, hasData, missing, retry } = useOperationLoad(result, () => selected.value)

const route = (method: string) => httpOperationRoute(props.service.name, props.path.path, method)

// The shown method stays as it is, so the history doesn't fill up with the same view. Another
// method is a navigation like any link (a new tab on Ctrl/Cmd or a middle click, see TabbedLayout).
function show(event: MouseEvent, method: string, navigate: (e: MouseEvent) => unknown) {
    if (method === selected.value) {
        event.preventDefault()
        return
    }
    navigate(event)
}

const { formatLastOrNever, formatLastTitle } = usePrettyDates()

const allOperationsDeprecated = computed(() => !!props.path.operations?.length && props.path.operations.every(o => o.deprecated))

// the errors of the specification: of the path and of every method
const errors = computed(() => {
    const errors: Error[] = []
    if (props.path.status !== 'valid' && props.path.errors) {
        errors.push(...props.path.errors)
    }
    for (const op of props.path.operations ?? []) {
        if (op.status !== 'valid' && op.errors) {
            errors.push(...op.errors)
        }
    }
    return errors
})

useBreadcrumb(() => [{ text: props.path.path }])
</script>

<template>
    <div data-testid="http-path" class="http-path">
        <div class="path-header">
            <h1 class="path-title" data-testid="path">{{ path.path }}</h1>
            <span v-if="allOperationsDeprecated" class="path-deprecated" data-testid="path-deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span>
        </div>
        <p v-if="path.summary" class="operation-summary">{{ path.summary }}</p>
        <p v-if="path.description" class="operation-description">{{ path.description }}</p>
        <service-status :errors="errors" />

        <div v-if="methods.length > 0" class="method-buttons" role="group" aria-label="Method">
            <router-link v-for="method in methods" :key="method" :to="route(method)" custom v-slot="{ href, navigate }">
                <a :href="href" role="button" class="method-button" :aria-pressed="method === selected" :title="operationTitle(infoOf(method))"
                    @click="show($event, method, navigate)">
                    <span class="badge operation" :class="operationBadgeClass(infoOf(method))">{{ method.toUpperCase() }}
                        <span class="bi bi-exclamation-triangle-fill yellow" v-if="infoOf(method).deprecated"></span>
                    </span>
                    <span v-if="infoOf(method).status !== 'valid'" class="method-failed num-failure" data-testid="button-invalid">invalid</span>
                    <span v-if="infoOf(method).metrics.requests_errors_total > 0" class="method-failed num-failure" data-testid="button-failed">{{ infoOf(method).metrics.requests_errors_total }} failed</span>
                    <span v-if="infoOf(method).override" class="badge operation override ms-1">override</span>
                </a>
            </router-link>
        </div>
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
