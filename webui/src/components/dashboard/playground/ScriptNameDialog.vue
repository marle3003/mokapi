<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import { useModalDialog } from '@/composables/use-modal-dialog'
import { validateScriptName } from '@/composables/playground-drafts'

// Asks for the name of a script: for an empty script and for Rename.
const props = defineProps<{
    title: string
    // the label of the button
    action: string
    initial: string
    // the names that are taken
    existing: string[]
    // what the user should know before, e.g. that renaming stops the script
    notice?: string
}>()
const emit = defineEmits<{
    submit: [name: string]
    close: []
}>()

const modalEl = useTemplateRef('modalEl')
const { hideThen } = useModalDialog(modalEl, () => emit('close'))

const name = ref(props.initial)
const error = ref<string>()

function submit() {
    error.value = validateScriptName(name.value, props.existing)
    if (!error.value) {
        hideThen(() => emit('submit', name.value))
    }
}
</script>

<template>
    <div class="modal fade playground-dialog" tabindex="-1" ref="modalEl" aria-hidden="true" aria-labelledby="playground-name-title">
        <div class="modal-dialog">
            <div class="modal-content">
                <form novalidate @submit.prevent="submit">
                    <div class="modal-header">
                        <h5 class="modal-title" id="playground-name-title">{{ title }}</h5>
                        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                    </div>
                    <div class="modal-body">
                        <p v-if="notice" class="text-body-secondary small" data-testid="name-notice">{{ notice }}</p>
                        <label class="form-label small mb-1" for="playground-name">Name</label>
                        <input type="text" id="playground-name" name="name" class="form-control form-control-sm" :class="{ 'is-invalid': error }"
                            autocomplete="off" spellcheck="false" v-model="name">
                        <div class="invalid-feedback" v-if="error">{{ error }}</div>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-sm btn-outline-secondary" data-bs-dismiss="modal">Cancel</button>
                        <button type="submit" class="btn btn-sm btn-primary">{{ action }}</button>
                    </div>
                </form>
            </div>
        </div>
    </div>
</template>
