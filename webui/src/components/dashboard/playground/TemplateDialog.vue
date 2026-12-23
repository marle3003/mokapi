<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { Modal } from 'bootstrap'
import { useDashboard } from '@/composables/dashboard'
import { uniqueScriptName, validateScriptName } from '@/composables/playground-drafts'
import {
    defaultChoices, disabledReason, playgroundTemplates, renderTemplate, scriptLanguage, templateGroups, useTemplateOptions,
} from '@/composables/playground-templates'

const props = defineProps<{
    // the names of the existing scripts
    existing: string[]
}>()
const emit = defineEmits<{
    (e: 'create', name: string, source: string): void
    (e: 'close'): void
}>()

const { options, isLoading, close } = useTemplateOptions(useDashboard().dashboard.value)

const modalEl = useTemplateRef('modalEl')
let modal: Modal | undefined

onMounted(() => {
    modal = new Modal(modalEl.value!)
    modalEl.value!.addEventListener('hidden.bs.modal', () => emit('close'))
    modal.show()
})

onBeforeUnmount(() => {
    close()
    modal?.dispose()
})

const selectedId = ref(playgroundTemplates[0].id)
const template = computed(() => playgroundTemplates.find(t => t.id === selectedId.value)!)
const reason = computed(() => disabledReason(template.value, options.value))

// the options the user picked, the first option of a placeholder otherwise
const picked = ref<Record<string, string>>({})
const choices = computed(() => ({ ...defaultChoices(template.value, options.value), ...picked.value }))

const name = ref('')
const error = ref<string>()

watch(template, t => {
    picked.value = {}
    error.value = undefined
    name.value = uniqueScriptName(t.fileName, props.existing)
}, { immediate: true })

function create() {
    error.value = validateScriptName(name.value, props.existing)
    if (error.value) {
        return
    }
    emit('create', name.value, renderTemplate(template.value, options.value, choices.value, scriptLanguage(name.value)))
    modal?.hide()
}
</script>

<template>
    <div class="modal fade" id="playground-template" tabindex="-1" ref="modalEl" aria-hidden="true" aria-labelledby="playground-template-title">
        <div class="modal-dialog modal-lg">
            <div class="modal-content">
                <form novalidate @submit.prevent="create">
                    <div class="modal-header">
                        <h5 class="modal-title" id="playground-template-title">New script from a template</h5>
                        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                    </div>
                    <div class="modal-body">
                        <fieldset v-for="group in templateGroups" :key="group.name" class="mb-3">
                            <legend class="h6">{{ group.name }}</legend>
                            <div v-for="t in group.templates" :key="t.id" class="form-check" :title="disabledReason(t, options)">
                                <input type="radio" class="form-check-input" name="template" :id="`template-${t.id}`" :value="t.id"
                                    :disabled="disabledReason(t, options) !== undefined" v-model="selectedId">
                                <label class="form-check-label" :for="`template-${t.id}`">{{ t.title }}</label>
                            </div>
                        </fieldset>
                        <p v-if="isLoading" class="text-body-secondary small">Loading APIs...</p>
                        <p v-if="reason" class="text-body-secondary small" data-testid="template-reason">Not available: {{ reason }}</p>
                        <template v-else>
                            <div v-for="p in template.placeholders" :key="p.key" class="mb-2">
                                <label class="form-label small mb-1" :for="`placeholder-${p.key}`">{{ p.label }}</label>
                                <select class="form-select form-select-sm" :id="`placeholder-${p.key}`" 
                                    :value="choices[p.key]" @change="picked[p.key] = ($event.target as HTMLSelectElement).value">
                                    <option v-for="o in options[p.kind]" :key="o.label" :value="o.label">{{ o.label }}</option>
                                </select>
                            </div>
                            <div class="mb-2">
                                <label class="form-label small mb-1" for="template-name">Name</label>
                                <input type="text" id="template-name" class="form-control form-control-sm" :class="{ 'is-invalid': error }"
                                    autocomplete="off" spellcheck="false" v-model="name">
                                <div class="invalid-feedback" v-if="error">{{ error }}</div>
                            </div>
                        </template>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-sm btn-outline-secondary" data-bs-dismiss="modal">Cancel</button>
                        <button type="submit" class="btn btn-sm btn-primary" :disabled="reason !== undefined">Create</button>
                    </div>
                </form>
            </div>
        </div>
    </div>
</template>
