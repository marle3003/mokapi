<script setup lang="ts">
import { useId } from 'vue';
import SourceView from './SourceView.vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage';

withDefaults(defineProps<{
    schema: Schema | SchemaFormat
    // of the button that opens the dialog
    label?: string
    title?: string
    source?: {
        filename: string
    }
}>(), {
    label: 'Expand'
})

const { formatSchema } = usePrettyLanguage()
const id = useId()
</script>

<template>
    <div data-testid="expand">
        <button type="button" class="btn btn-primary btn-sm" data-bs-toggle="modal" :data-bs-target="'#'+id">{{ label }}</button>
        <!-- in the body: inside a detail panel (own stacking context) the modal would be below its backdrop -->
        <teleport to="body">
            <div class="modal fade" :id="id" tabindex="-1" aria-hidden="true" :aria-labelledby="id+'title'">
                <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable">
                    <div class="modal-content">
                        <div class="modal-header" v-if="title">
                            <h6 :id="id+'title'" class="modal-title">{{ title }}</h6>
                            <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                        </div>
                        <div class="modal-body">
                            <div class="codeBlock">
                                <source-view :source="{ preview: { content: formatSchema(schema), contentType: 'application/json' }}" :hide-content-type="true" :filename="source?.filename" />
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </teleport>
    </div>
</template>