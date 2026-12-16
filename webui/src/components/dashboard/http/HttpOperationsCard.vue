<script setup lang="ts">
import { type PropType, computed } from 'vue';
import { useRouter, useRoute } from '@/router';
import { usePrettyDates } from '@/composables/usePrettyDate';

const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
    path: { type: Object as PropType<HttpPath>, required: true }
})

const { format, formatShort } = usePrettyDates()

const operations = computed(() => {
    if (!props.path.operations) {
        return [];
    }
    return [...props.path.operations].sort(comparePath)
})

function comparePath(o1: HttpOperationInfo, o2: HttpOperationInfo) {
    const name1 = o1.method.toLowerCase()
    const name2 = o2.method.toLowerCase()
    return name1.localeCompare(name2)
}

const route = useRoute()
const router = useRouter()
function goToOperation(operation: HttpOperationInfo, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = route.httpOperation(props.service, props.path, operation);
    if (openInNewTab) {
    const routeData = router.resolve(to);
    window.open(routeData.href, '_blank')
  } else {
    router.push(to)
  }
}
function showWarningColumn(){
    if (!operations.value){
        return false
    }
    for (const operation of operations.value){
        if (operation.deprecated){
            return true
        }
    }
    return false
}
function lastRequest(op: HttpOperationInfo){
    const n = op.metrics.request_timestamp
    if (n == 0){
        return '-'
    }
    return formatShort(n)
}
function lastRequestTitle(op: HttpOperationInfo): string | undefined {
    const n = op.metrics.request_timestamp
    return n == 0 ? undefined : format(n)
}

function requests(op: HttpOperationInfo){
    return op.metrics.requests_total
}

function errors(op: HttpOperationInfo){
    return op.metrics.requests_errors_total
}
function operationCssClass(operation: HttpOperationInfo): string {
    if (operation.status === 'valid') {
        return operation.method
    }
    return 'border border-danger text-danger bg-transparent'
}
function errorMessages(operation: HttpOperationInfo): string {
    if (operation.errors && operation.errors.length > 0) {
        return `${operation.errors.map(x => x.message).join(' ')}`
    }
    return ''
}
</script>

<template>
    <section class="card" aria-labelledby="methods-title">
        <div class="card-body">
            <h2 id="methods-title" class="card-title text-center">Methods</h2>
            <div class="table-responsive-sm">
                <table class="table dataTable selectable" data-testid="methods" aria-labelledby="methods-title">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left col-1">Method</th>
                            <th scope="col" class="text-left col-2">Operation ID</th>
                            <th scope="col" class="text-left col">Summary</th>
                            <th scope="col" class="text-center col-2">Last Request</th>
                            <th scope="col" class="text-center col-1" title="Total requests / error responses">Req / Err</th>
                            <th scope="col" class="text-left col-1" v-if="showWarningColumn()">Warning</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="operation in operations" :key="operation.method" @click="goToOperation(operation)" @mousedown.middle="goToOperation(operation, true)">
                            <td>
                                <router-link @click.stop :to="route.httpOperation(props.service, props.path, operation)" :title="errorMessages(operation)">
                                    <span class="badge operation" :class="operationCssClass(operation)">{{ operation.method.toUpperCase() }}
                                        <span class="bi bi-exclamation-triangle-fill yellow" style="vertical-align: middle;" v-if="operation.deprecated"></span>
                                        <i class="bi bi-x-circle-fill red" style="vertical-align: middle;" v-if="operation.status !== 'valid'" role="img" aria-label="Operation status invalid"></i>
                                    </span>
                                </router-link>
                            </td>
                            <td>{{ operation.operationId }}</td>
                            <td>{{ operation.summary }}</td>
                            <td class="text-center text-nowrap" :title="lastRequestTitle(operation)">{{ lastRequest(operation) }}</td>
                            <td class="text-center">
                                <span>{{ requests(operation) }}</span>
                                <span> / </span>
                                <span v-bind:class="{'text-danger': errors(operation) > 0}">{{ errors(operation) }}</span>
                            </td>
                            <td v-if="showWarningColumn()"><span v-if="operation.deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span></td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </div>
    </section>
</template>