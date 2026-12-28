<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useModalDialog } from '@/composables/use-modal-dialog'
import { uniqueScriptName, validateScriptName } from '@/composables/playground-drafts'
import {
    defaultChoices, disabledReason, renderTemplate, scriptLanguage, type PlaygroundTemplate, type TemplateOptions,
} from '@/composables/playground-templates'

// Asks for what a template needs: the API, operation or topic it points to, and the name of the script.
const props = defineProps<{
    template: PlaygroundTemplate
    options: TemplateOptions
    // the names of the existing scripts
    existing: string[]
}>()
const emit = defineEmits<{
    (e: 'create', name: string, source: string): void
    (e: 'close'): void
}>()

const modalEl = useTemplateRef('modalEl')
const { hideThen } = useModalDialog(modalEl, () => emit('close'))

// the APIs can go away while the dialog is open
const reason = computed(() => disabledReason(props.template, props.options))

// the options the user picked, the first option of a placeholder otherwise
const picked = ref<Record<string, string>>({})
const choices = computed(() => ({ ...defaultChoices(props.template, props.options), ...picked.value }))

const name = ref(uniqueScriptName(props.template.fileName, props.existing))
const error = ref<string>()

function create() {
    error.value = validateScriptName(name.value, props.existing)
    if (error.value) {
        return
    }
    const source = renderTemplate(props.template, props.options, choices.value, scriptLanguage(name.value))
    hideThen(() => emit('create', name.value, source))
}
</script>

<template>
    <div class="modal fade playground-dialog" id="playground-template" tabindex="-1" ref="modalEl" aria-hidden="true" aria-labelledby="playground-template-title">
        <div class="modal-dialog">
            <div class="modal-content">
                <form novalidate @submit.prevent="create">
                    <div class="modal-header">
                        <h5 class="modal-title" id="playground-template-title">{{ template.title }}</h5>
                        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                    </div>
                    <div class="modal-body">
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
