<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import {
    applyOverride,
    formatSince,
    formFromOverride,
    overrideBody,
    overrideFileName,
    overrideScript,
    removeOverride,
    statusOptions,
    useOverrideDisclosure,
    validateOverrideForm,
} from '@/composables/http-override'
import HttpOverrideScriptDialog from './HttpOverrideScriptDialog.vue'

const props = defineProps<{
    serviceName: string
    // path template of the spec
    path: string
    operation: HttpOperation
}>()
const emit = defineEmits<{ (e: 'changed'): void }>()

// the live override is written through the REST API, which the recorded demo doesn't have
const isDemo = useDashboard().getMode() === 'demo'

// one line until an override is active or the user opens it
const { open, toggle } = useOverrideDisclosure(() => !!props.operation.override)

const options = computed(() => statusOptions(props.operation.responses))
const form = reactive(formFromOverride(props.operation.override, props.operation.responses))
const selected = computed(() => options.value.find(o => o.key === form.key))
const errors = computed(() => validateOverrideForm(form))
const isValid = computed(() => Object.keys(errors.value).length === 0)

// The operation is loaded again every few seconds: refill the form only when the override differs
watch(() => JSON.stringify(props.operation.override ?? null), () => {
    Object.assign(form, formFromOverride(props.operation.override, props.operation.responses))
})

const busy = ref(false)
const failure = ref('')

async function change(action: () => Promise<void>) {
    busy.value = true
    failure.value = ''
    try {
        await action()
        emit('changed')
    } catch (err) {
        failure.value = err instanceof Error ? err.message : String(err)
    } finally {
        busy.value = false
    }
}

const apply = () => change(() => applyOverride(props.serviceName, props.operation.method, props.path, overrideBody(form)))
const remove = () => change(() => removeOverride(props.serviceName, props.operation.method, props.path))

const scriptVisible = ref(false)
const script = computed(() => overrideScript({
    api: props.serviceName,
    method: props.operation.method,
    path: props.path,
    operationId: props.operation.operationId,
    ...overrideBody(form),
}))
const scriptFileName = computed(() => overrideFileName({ ...props.operation, path: props.path }))
</script>

<template>
    <section class="operation-override" aria-labelledby="override-title" data-testid="override-card">
        <h2 id="override-title" class="override-heading">
            <button type="button" class="override-toggle" :aria-expanded="open" aria-controls="override-form" @click="toggle()">
                <span class="bi" :class="open ? 'bi-chevron-down' : 'bi-chevron-right'" aria-hidden="true"></span>Override</button>
        </h2>
        <div v-if="open" id="override-form" class="override-body">
            <p v-if="isDemo" class="text-body-secondary small" data-testid="override-demo">Overrides are not available in the demo.</p>
            <form @submit.prevent="apply" novalidate>
                <fieldset :disabled="isDemo || busy">
                    <div class="row mb-2 align-items-start">
                        <label for="override-status" class="col-2 col-form-label col-form-label-sm">Status</label>
                        <div class="col-4">
                            <select id="override-status" class="form-select form-select-sm" v-model="form.key">
                                <option value="">no change</option>
                                <option v-for="option in options" :key="option.key" :value="option.key">{{ option.label }}</option>
                            </select>
                        </div>
                        <div class="col-3" v-if="selected?.needsCode">
                            <input id="override-code" type="text" inputmode="numeric" class="form-control form-control-sm" aria-label="Status code"
                                :class="{ 'is-invalid': errors.code }" v-model="form.code" placeholder="e.g. 503">
                            <div class="invalid-feedback" v-if="errors.code">{{ errors.code }}</div>
                        </div>
                    </div>
                    <div class="row mb-2 align-items-start">
                        <label for="override-delay" class="col-2 col-form-label col-form-label-sm">Delay</label>
                        <div class="col-4">
                            <div class="input-group input-group-sm">
                                <input id="override-delay" type="text" inputmode="numeric" class="form-control" :class="{ 'is-invalid': errors.delay }" v-model="form.delay">
                                <span class="input-group-text">ms</span>
                                <div class="invalid-feedback" v-if="errors.delay">{{ errors.delay }}</div>
                            </div>
                        </div>
                    </div>
                    <div class="d-flex gap-2">
                        <button type="submit" class="btn btn-sm btn-primary" :disabled="!isValid">Apply</button>
                        <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="!operation.override" @click="remove">Remove</button>
                        <button type="button" class="btn btn-sm btn-outline-secondary ms-auto" :disabled="isDemo" @click="scriptVisible = true">Show as script</button>
                    </div>
                </fieldset>
            </form>
            <div v-if="failure" class="alert alert-danger py-2 px-3 mt-3 mb-0 small" role="alert">{{ failure }}</div>
            <p v-if="operation.override" class="mt-3 mb-0" data-testid="override-active">
                <span class="bi bi-circle-fill text-success me-1" style="font-size: 0.6rem;"></span>
                Active since {{ formatSince(operation.override.since) }} · applies after all handlers
            </p>
        </div>
    </section>
    <http-override-script-dialog v-model:visible="scriptVisible" :script="script" :filename="scriptFileName" />
</template>
