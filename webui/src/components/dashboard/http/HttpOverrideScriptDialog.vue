<script setup lang="ts">
import { computed, onMounted, useTemplateRef, watch } from 'vue'
import { Modal } from 'bootstrap'
import SourceView from '../SourceView.vue'

const props = defineProps<{
    visible: boolean
    script: string
    filename: string
}>()
const emit = defineEmits<{ (e: 'update:visible', visible: boolean): void }>()

const modalEl = useTemplateRef('modalEl')
let modal: Modal | null = null

onMounted(() => {
    modal = new Modal(modalEl.value!)
    modalEl.value!.addEventListener('hidden.bs.modal', () => emit('update:visible', false))
    if (props.visible) {
        modal.show()
    }
})

watch(() => props.visible, visible => {
    if (visible) {
        modal?.show()
    } else {
        modal?.hide()
    }
})

const source = computed<Source>(() => ({ preview: { content: props.script, contentType: 'application/javascript' } }))
</script>

<template>
    <div class="modal fade" id="override-script" tabindex="-1" ref="modalEl" aria-hidden="true" aria-labelledby="override-script-title">
        <div class="modal-dialog modal-lg">
            <div class="modal-content">
                <div class="modal-header">
                    <h5 class="modal-title" id="override-script-title">Override as script</h5>
                    <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                </div>
                <div class="modal-body">
                    <p class="small">
                        Put the file into your Mokapi project to keep this override. It runs after the other handlers,
                        the script is not identical to the override (see the comment in the script).
                    </p>
                    <source-view v-if="visible" :source="source" :filename="filename" hide-content-type :max-height="500" />
                </div>
            </div>
        </div>
    </div>
</template>
