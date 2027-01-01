<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import ActionParameters from '../ActionParameters.vue'
import ResponseDiff from './ResponseDiff.vue'
import PlaygroundBadge from '../PlaygroundBadge.vue'
import { httpEventOperationRoute } from '@/composables/breadcrumb'
import { isPlaygroundScript } from '@/composables/playground-script'
import { bodyChangesText, changeText, handlerAction, listedChanges, moreChangesText, responseDiffs, traceRowNumber, traceRows, traceStepError, traceStepParts, traceStepTitle, unchangedHandlersText, unlistedChanges, type TraceRow } from '@/composables/http-trace'

// A compact trace is for a narrow view: a handler and the override list status code and header
// changes and sum up the changes of body and data in one line. Otherwise a step with changes shows
// the response before and after it as a diff.
const props = defineProps<{ event: ServiceEvent, compact?: boolean }>()

const eventData = computed(() => props.event.data as HttpEventData)
const trace = computed(() => eventData.value.trace ?? [])
const actions = computed(() => eventData.value.actions ?? [])

const diffs = computed(() => props.compact ? new Map() : responseDiffs(trace.value, actions.value))

const operationRoute = computed(() => httpEventOperationRoute(props.event.traits))

// A failing step is the last one: the response the client got is its outcome
const failedStatus = computed(() => trace.value.some(s => s.error) ? eventData.value.response?.statusCode : undefined)

// A group of handlers without changes is keyed by the index of its first step. It has its own set,
// so group 6 and handler step 6 don't collide.
const expanded = reactive(new Set<number>())
const expandedGroups = reactive(new Set<number>())
function toggle(set: Set<number>, key: number) {
    if (!set.delete(key)) {
        set.add(key)
    }
}

// useFetch caches events, so switching to a cached request keeps this component mounted
watch(() => props.event.id, () => {
    expanded.clear()
    expandedGroups.clear()
})

const groupKey = (group: Extract<TraceRow, { kind: 'unchangedHandlers' }>) => group.steps[0].index
const isOpen = (group: Extract<TraceRow, { kind: 'unchangedHandlers' }>) => expandedGroups.has(groupKey(group))

// an expanded group stays in place and is followed by the rows of its handlers
const rows = computed<TraceRow[]>(() => traceRows(trace.value, actions.value).flatMap(row =>
    row.kind === 'unchangedHandlers' && isOpen(row) ? [row, ...row.steps] : [row]))
const hasGroups = computed(() => rows.value.some(row => row.kind === 'unchangedHandlers'))

// the request step summarizes the request of the event
function stepParts(step: HttpTraceStep) {
    return traceStepParts(step, eventData.value.request)
}

function actionOf(step: HttpTraceStep): Action | undefined {
    return handlerAction(step, actions.value)
}
</script>

<template>
    <ol class="trace list-unstyled mb-0" :class="{ 'has-groups': hasGroups }" aria-label="Trace">
        <template v-for="row in rows" :key="row.kind === 'step' ? `step-${row.index}` : `group-${groupKey(row)}`">
        <li v-if="row.kind === 'unchangedHandlers'" data-kind="unchanged-handlers">
            <span class="number">{{ traceRowNumber(row) }}</span>
            <div class="step">
                <div class="summary">
                    <span class="title">Handler</span>
                    <span>{{ unchangedHandlersText(row.steps.length) }}</span>
                    <button type="button" class="btn btn-link p-0" :aria-expanded="isOpen(row)"
                            :aria-label="`${isOpen(row) ? 'Hide' : 'Show'} ${row.steps.length} handlers without changes`"
                            @click="toggle(expandedGroups, groupKey(row))">
                        {{ isOpen(row) ? 'Hide' : 'Show' }}
                    </button>
                </div>
            </div>
        </li>
        <li v-else :data-kind="row.step.kind" :class="{ failed: row.step.error }">
            <span class="number">{{ traceRowNumber(row) }}</span>
            <div class="step">
                <div class="summary">
                    <span class="title">{{ traceStepTitle(row.step) }}</span>
                    <template v-if="row.step.kind === 'operation'">
                        <router-link v-if="operationRoute" :to="operationRoute">
                            <span class="badge operation" :class="row.step.method.toLowerCase()">{{ row.step.method }}</span> <span class="path">{{ row.step.path }}</span>
                        </router-link>
                        <span v-else><span class="badge operation" :class="row.step.method.toLowerCase()">{{ row.step.method }}</span> <span class="path">{{ row.step.path }}</span></span>
                    </template>
                    <span v-if="stepParts(row.step).length > 0">{{ stepParts(row.step).join(' · ') }}</span>
                    <playground-badge v-if="row.step.kind === 'handler' && isPlaygroundScript(row.step.tags?.file)" />
                    <span v-if="row.step.error" class="text-danger">{{ traceStepError(row.step, eventData) }}</span>
                    <span v-if="row.step.error && failedStatus" class="text-danger">→ {{ failedStatus }}</span>
                </div>

                <template v-if="row.step.kind === 'handler' || row.step.kind === 'override'">
                    <response-diff v-if="diffs.get(row.index)" :rows="diffs.get(row.index)!" />
                    <ul v-else-if="compact && (listedChanges(row.step).length || bodyChangesText(row.step) || unlistedChanges(row.step))" class="changes list-unstyled mb-0">
                        <li v-for="(change, changeIndex) in listedChanges(row.step)" :key="changeIndex">
                            <span class="path">{{ change.path }}</span> {{ changeText(change) }}
                        </li>
                        <li v-if="bodyChangesText(row.step)">{{ bodyChangesText(row.step) }}</li>
                        <li v-if="unlistedChanges(row.step)" class="text-muted">{{ moreChangesText(unlistedChanges(row.step)) }}</li>
                    </ul>
                    <ul v-else-if="row.step.changes?.length" class="changes list-unstyled mb-0">
                        <li v-for="(change, changeIndex) in row.step.changes" :key="changeIndex">
                            <span class="path">{{ change.path }}</span> {{ changeText(change) }}
                        </li>
                        <li v-if="row.step.moreChanges" class="text-muted">{{ moreChangesText(row.step.moreChanges) }}</li>
                    </ul>
                </template>
                <template v-if="row.step.kind === 'handler'">
                    <template v-if="actionOf(row.step)">
                        <div v-if="actionOf(row.step)!.error" class="text-danger">{{ actionOf(row.step)!.error!.message }}</div>
                        <ul v-if="actionOf(row.step)!.logs?.length" class="logs list-unstyled mb-0">
                            <li v-for="(log, logIndex) in actionOf(row.step)!.logs" :key="logIndex">
                                <span class="level">{{ log.level }}:</span> {{ log.message }}
                            </li>
                        </ul>
                        <button type="button" class="btn btn-link p-0" :aria-expanded="expanded.has(row.index)" @click="toggle(expanded, row.index)">
                            {{ expanded.has(row.index) ? 'Hide' : 'Show' }} request/response
                        </button>
                        <action-parameters v-if="expanded.has(row.index)" :action="actionOf(row.step)!" :id-prefix="'trace-'+row.index" />
                    </template>
                </template>
            </div>
        </li>
        </template>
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
/* fits a range like 17-25 */
.has-groups .number {
    flex-basis: 3.5rem;
    white-space: nowrap;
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
