<script setup lang="ts">
import { watch, reactive, useId, ref, shallowRef, computed, onMounted, onBeforeUnmount } from 'vue'
import '../../plugins/ace-editor/ace-config';
import SourceView from './SourceView.vue'
import { transformPath } from '@/composables/site-base'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage';
import { useDashboard } from '@/composables/dashboard';
import { useConnection } from '@/composables/connection';
import type { Example } from '@/types/dashboard';

declare interface State {
    source: { preview: Data | undefined, binary: Data | undefined }
    // the example could not be generated, says nothing about the content in the editor
    exampleError: string
    errors: string
    result: unknown
    validated: boolean
    validating: boolean
    // a click on "Example" that waits for the example to arrive
    waitingForExample: boolean
    view: 'preview' | 'binary'
}

declare interface ExampleRequest {
    name?: string
    path?: string[]
}

const props = withDefaults(defineProps<{
    schema: SchemaFormat
    example?: ExampleRequest
    title?: string
    source: {
        filename?: string
        preview?: Data,
        binary?: Data
    }
    exampleEnabled?: boolean
}>(), {
    title: 'Data Validator',
    exampleEnabled: true
})

const { formatLanguage } = usePrettyLanguage()
const { dashboard } = useDashboard()
const connection = useConnection()
const id = useId()
const modal = ref<HTMLElement>()

const state = reactive<State>({
    source: { preview: undefined, binary: undefined },
    exampleError: '',
    errors: '',
    result: null,
    validated: false,
    validating: false,
    waitingForExample: false,
    view: 'preview'
})

type ExampleHandle = ReturnType<typeof dashboard.value.getExample>

const currentExample = shallowRef<ExampleHandle | null>(null)
let isOpen = false
let validationRun = 0
const progress = computed(() => state.validating ? 'Validating...' : state.waitingForExample ? 'Loading example...' : '')

function buildExampleRequest() {
    const contentTypes: string[] = []
    if (state.source.preview) contentTypes.push(state.source.preview.contentType)
    if (state.source.binary) contentTypes.push(state.source.binary.contentType)
    return {
        name: props.example?.name,
        path: props.example?.path,
        schema: props.schema,
        contentTypes
    }
}

function loadExample() {
    if (!props.exampleEnabled) return
    currentExample.value = dashboard.value.getExample(buildExampleRequest())
}

// Schema/Source haben sich geändert: altes Example verwerfen.
// Neu geladen wird nur, wenn der Dialog gerade offen ist.
function invalidateExample() {
    currentExample.value = null
    if (isOpen) loadExample()
}

function onShow() {
    isOpen = true
    if (!currentExample.value) loadExample()
}
function onHidden() {
    isOpen = false
    // a click during the closing animation
    discardExampleClick()
}
function discardExampleClick() {
    state.waitingForExample = false
}

onMounted(() => {
    modal.value?.addEventListener('show.bs.modal', onShow)
    modal.value?.addEventListener('hide.bs.modal', discardExampleClick)
    modal.value?.addEventListener('hidden.bs.modal', onHidden)
})
onBeforeUnmount(() => {
    modal.value?.removeEventListener('show.bs.modal', onShow)
    modal.value?.removeEventListener('hide.bs.modal', discardExampleClick)
    modal.value?.removeEventListener('hidden.bs.modal', onHidden)
})

watch(() => props.source, (source) => {
    const content = state.source.preview?.content
    state.source.preview = source.preview
        ? { ...source.preview, content: content || source.preview.content }
        : undefined
    state.source.binary = source.binary ? { ...source.binary } : undefined
    invalidateExample()
}, { immediate: true })

watch([() => props.schema, () => props.example], invalidateExample)

function setExample() {
    if (!currentExample.value) loadExample()
    if (currentExample.value!.isLoading) {
        state.waitingForExample = true
        state.exampleError = ''
    } else {
        insertExample()
    }
}

watch(() => currentExample.value?.isLoading, (loading) => {
    if (!loading && state.waitingForExample) insertExample()
})

function insertExample() {
    state.waitingForExample = false
    const { error, data } = currentExample.value!
    // the next click gets a new example, also after an error
    currentExample.value!.next()
    state.exampleError = error ?? ''
    if (error) return

    const [first, second] = data
    if (state.source.preview) insertInto(state.source.preview, first)
    if (state.source.binary) insertInto(state.source.binary, data.length > 1 ? second : first)
}

function insertInto(target: Data, item: Example | undefined) {
    if (item?.error) {
        state.exampleError = item.error
    } else if (item) {
        target.content = item.value
        discardValidation()
    }
}

// The result of a validation belongs to the content it was started with, also if it is still running.
function discardValidation() {
    validationRun++
    state.validating = false
    state.validated = false
    state.errors = ''
    state.result = null
}

async function validate() {
    const isPreview = state.view === 'preview'
    const current = isPreview ? state.source.preview : state.source.binary
    const other = isPreview ? state.source.binary : state.source.preview
    if (!current) return

    const run = ++validationRun
    state.validating = true
    state.validated = false
    state.exampleError = ''

    const body = {
        format: props.schema.format,
        schema: props.schema.schema,
        data: isPreview ? current.content : btoa(current.content ?? ''),
        contentType: current.contentType
    }
    const query = state.source.binary && other
        ? `?outputFormat=${encodeURIComponent(other.contentType)}`
        : ''

    try {
        const res = await connection.monitoredFetch(transformPath('/api/schema/validate' + query), {
            method: 'POST',
            body: JSON.stringify(body),
            headers: { 'Content-Type': 'application/json' }
        })
        const isJson = res.headers.get('content-type')?.includes('application/json')
        const data = isJson ? await res.json() : await res.text()
        if (run !== validationRun) return
        state.validated = true

        if (res.status === 400) {
            state.errors = ''
            state.result = data
            return
        }
        if (!res.ok) {
            state.errors = typeof data === 'string' ? data : JSON.stringify(data)
            state.result = null
            return
        }

        state.errors = ''
        state.result = null
        const first = (data as Example[])[0]
        if (!first) return

        const decoded = atob(first.value)
        if (isPreview && state.source.binary) {
            state.source.binary.content = decoded
        } else if (state.source.preview) {
            state.source.preview.content = formatLanguage(decoded, first.contentType)
        }
    } catch (e) {
        if (run !== validationRun) return
        state.validated = true
        state.result = null
        state.errors = e instanceof Error ? e.message : String(e)
    } finally {
        if (run === validationRun) state.validating = false
    }
}

function update(event: { content: string, type: string }) {
    // an example that arrives now must not replace what the user entered
    discardExampleClick()
    if (event.type === 'preview' && state.source.preview) {
        state.source.preview.content = event.content
    }
    if (event.type === 'binary' && state.source.binary) {
        state.source.binary.content = event.content
    }
}

function switchSource(e: 'preview' | 'binary') {
    state.view = e
}

function formatResult(result: unknown): string {
    const [html, count] = formatResultItem(result)
    return `<div>error count ${count}: ${html}</div>`
}

function formatResultItem(result: unknown): [string, number] {
    if (Array.isArray(result)) {
        let html = '<ul>'
        let sum = 0
        for (const item of result) {
            const [msg, count] = formatResultItem(item)
            html += `<li>${msg}</li>`
            sum += count
        }
        return [html + '</ul>', sum]
    }
    if (result !== null && typeof result === 'object') {
        const { schema, message, errors } = result as { schema: string, message: string, errors?: unknown }
        const head = `${schema}: ${message}`
        if (Array.isArray(errors)) {
            const [list, count] = formatResultItem(errors)
            return [head + list, count]
        }
        return [head, 1]
    }
    return [String(result), 1]
}
</script>

<template>
    <div>
        <button type="button" class="btn btn-primary btn-sm" data-bs-toggle="modal" :data-bs-target="'#'+id">{{ exampleEnabled ? 'Example & Validate' : 'Validate' }}</button>
        <!-- in the body: inside a detail panel (own stacking context) the modal would be below its backdrop -->
        <teleport to="body">
            <div ref="modal" class="modal fade" :id="id" tabindex="-1" aria-hidden="true" :aria-labelledby="id+'title'">
                <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable">
                    <div class="modal-content">
                        <div class="modal-header">
                            <h6 :id="id+'title'" class="modal-title">{{ title }}</h6>
                            <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                        </div>
                        <div class="modal-body">
                            <div class="alert alert-danger errors" role="alert" v-if="state.exampleError">{{ state.exampleError }}</div>
                            <div class="alert alert-danger errors" role="alert" v-if="state.errors.length > 0">{{ state.errors }}</div>
                            <div class="alert alert-danger" role="alert" v-if="state.result">
                                <span v-html="formatResult(state.result)"></span>
                            </div>
                            <source-view :filename="source?.filename" v-model:source="state.source" :readonly="false" @update="update" @switch="switchSource" />
                        </div>
                        <div class="modal-footer justify-content-between">
                            <span class="float-start">
                                <span class="status" role="status">
                                    <span v-if="progress" class="loading"><span class="bi bi-arrow-repeat spin"></span> {{ progress }}</span>
                                    <span v-else-if="state.errors.length == 0 && state.result == null && state.validated" class="valid bi bi-check-circle-fill fade-in"> Valid</span>
                                    <span v-else-if="state.validated" class="failed bi bi-x-circle-fill fade-in"> Failed</span>
                                </span>
                            </span>
                            <div class="float-end">
                                <button v-if="exampleEnabled" type="button" class="btn btn-primary btn-sm" @click="setExample()">Example</button>
                                <button type="button" class="btn btn-primary btn-sm" :disabled="state.validating" @click="validate()">Validate</button>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </teleport>
    </div>
</template>

<style>
.modal-body .errors {
    white-space: pre-line;
}
.modal-footer button {
    margin-left: 15px;
}
.modal-footer .status {
    font-size: 16px;
    text-transform: none;
}
.modal-footer .status .valid {
    color: var(--color-green);
}
.modal-footer .status .failed {
    color: var(--color-red);
}
.modal-footer .status .loading {
    color: var(--color-blue);
}
.spin {
    display: inline-block;
    animation: spin 1s linear infinite;
}
@keyframes spin {
    from { transform: rotate(0deg); }
    to { transform: rotate(360deg); }
}
.fade-in {
    animation: fadeIn 0.5s ease-in-out;
}
@keyframes fadeIn {
    from { opacity: 0; }
    to { opacity: 1; }
}
</style>