<script setup lang="ts">
import { computed, reactive } from 'vue'
import ActionParameters from '../ActionParameters.vue'
import ResponseDiff from './ResponseDiff.vue'
import { httpEventOperationRoute } from '@/composables/breadcrumb'
import { bodyChangesText, changeText, handlerDiffs, listedChanges, moreChangesText, traceStepError, traceStepParts, traceStepTitle, unlistedChanges } from '@/composables/http-trace'

// A compact trace is for a narrow view: a handler lists status code and header changes and sums up
// the changes of body and data in one line. Otherwise a handler with changes shows the response
// before and after it as a diff.
const props = defineProps<{ event: ServiceEvent, compact?: boolean }>()

const eventData = computed(() => props.event.data as HttpEventData)
const trace = computed(() => eventData.value.trace ?? [])
const actions = computed(() => eventData.value.actions ?? [])

const diffs = computed(() => props.compact ? new Map() : handlerDiffs(trace.value, actions.value))

const operationRoute = computed(() => httpEventOperationRoute(props.event.traits))

// A failing step is the last one: the response the client got is its outcome
const failedStatus = computed(() => trace.value.some(s => s.error) ? eventData.value.response?.statusCode : undefined)

const expanded = reactive(new Set<number>())
function toggle(index: number) {
    if (!expanded.delete(index)) {
        expanded.add(index)
    }
}

// the request step summarizes the request of the event
function stepParts(step: HttpTraceStep) {
    return traceStepParts(step, eventData.value.request)
}

function actionOf(step: HttpTraceStep): Action | undefined {
    return step.kind === 'handler' && step.action !== undefined ? actions.value[step.action] : undefined
}
</script>

<template>
    <ol class="trace list-unstyled mb-0" aria-label="Trace">
        <li v-for="(step, index) in trace" :key="index" :data-kind="step.kind" :class="{ failed: step.error }">
            <span class="number">{{ index + 1 }}</span>
            <div class="step">
                <div class="summary">
                    <span class="title">{{ traceStepTitle(step) }}</span>
                    <template v-if="step.kind === 'operation'">
                        <router-link v-if="operationRoute" :to="operationRoute">
                            <span class="badge operation" :class="step.method.toLowerCase()">{{ step.method }}</span> <span class="path">{{ step.path }}</span>
                        </router-link>
                        <span v-else><span class="badge operation" :class="step.method.toLowerCase()">{{ step.method }}</span> <span class="path">{{ step.path }}</span></span>
                    </template>
                    <span v-if="stepParts(step).length > 0">{{ stepParts(step).join(' · ') }}</span>
                    <span v-if="traceStepError(step)" class="text-danger">{{ traceStepError(step) }}</span>
                    <span v-if="step.error && failedStatus" class="text-danger">→ {{ failedStatus }}</span>
                </div>

                <template v-if="step.kind === 'handler'">
                    <response-diff v-if="diffs.get(index)" :rows="diffs.get(index)!" />
                    <ul v-else-if="compact && (listedChanges(step).length || bodyChangesText(step) || unlistedChanges(step))" class="changes list-unstyled mb-0">
                        <li v-for="(change, changeIndex) in listedChanges(step)" :key="changeIndex">
                            <span class="path">{{ change.path }}</span> {{ changeText(change) }}
                        </li>
                        <li v-if="bodyChangesText(step)">{{ bodyChangesText(step) }}</li>
                        <li v-if="unlistedChanges(step)" class="text-muted">{{ moreChangesText(unlistedChanges(step)) }}</li>
                    </ul>
                    <ul v-else-if="step.changes?.length" class="changes list-unstyled mb-0">
                        <li v-for="(change, changeIndex) in step.changes" :key="changeIndex">
                            <span class="path">{{ change.path }}</span> {{ changeText(change) }}
                        </li>
                        <li v-if="step.moreChanges" class="text-muted">{{ moreChangesText(step.moreChanges) }}</li>
                    </ul>
                    <template v-if="actionOf(step)">
                        <div v-if="actionOf(step)!.error" class="text-danger">{{ actionOf(step)!.error!.message }}</div>
                        <ul v-if="actionOf(step)!.logs?.length" class="logs list-unstyled mb-0">
                            <li v-for="(log, logIndex) in actionOf(step)!.logs" :key="logIndex">
                                <span class="level">{{ log.level }}:</span> {{ log.message }}
                            </li>
                        </ul>
                        <button type="button" class="btn btn-link p-0" :aria-expanded="expanded.has(index)" @click="toggle(index)">
                            {{ expanded.has(index) ? 'Hide' : 'Show' }} request/response
                        </button>
                        <action-parameters v-if="expanded.has(index)" :action="actionOf(step)!" :id-prefix="'trace-'+index" />
                    </template>
                </template>
            </div>
        </li>
    </ol>
</template>

<style scoped>
.trace > li {
    display: flex;
    gap: 0.75rem;
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--color-border);
}
.trace > li:last-child {
    border-bottom: 0;
}
.number {
    flex: 0 0 1.5rem;
    color: var(--color-text);
    opacity: 0.6;
    text-align: right;
}
.failed .number {
    color: var(--bs-danger);
    opacity: 1;
}
.step {
    min-width: 0;
    flex: 1;
}
.summary {
    word-break: break-word;
}
.summary > * + * {
    margin-left: 0.5rem;
}
.title {
    font-weight: 600;
    display: inline-block;
    min-width: 6rem;
}
.changes, .logs {
    margin-top: 0.25rem;
    font-family: 'Fira Code', monospace;
    font-size: 0.85rem;
    overflow-wrap: anywhere;
}
.path {
    overflow-wrap: anywhere;
}
.changes .path {
    font-weight: 600;
}
.level {
    opacity: 0.7;
}
</style>
