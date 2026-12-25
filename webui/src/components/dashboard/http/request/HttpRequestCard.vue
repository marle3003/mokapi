<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import SchemaControls from '../SchemaControls.vue'
import SourceView from '../../SourceView.vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { pickByKey } from '@/composables/http-operation'

// The request body of an operation: its description, whether it is required, its schema and the
// controls below the schema. It is a section of the grid that puts it beside the response, see
// `.io-grid` in dashboard.css.
const props = defineProps<{
    operation: HttpOperation
    path: string
}>()

const { formatSchema } = usePrettyLanguage()
const titleId = useId()

// the content type is kept as its key, the objects are new after every reload of the service
const pickedType = ref<string>()
const content = computed(() => pickByKey(props.operation.requestBody?.contents, c => c.type, pickedType.value))

const name = computed(() => {
    const segments = props.path.split('/').reverse()
    for (const seg of segments) {
        if (seg === '') {
            continue
        }
        if (!seg.startsWith('{')) {
            return seg
        }
    }
    return ''
})
</script>

<template>
    <section class="io-section" :aria-labelledby="titleId">
        <div class="io-title">
            <h2 :id="titleId">Request body</h2>
        </div>

        <div class="io-info">
            <template v-if="operation.requestBody">
                <p v-if="operation.requestBody.description" class="io-description">{{ operation.requestBody.description }}</p>
                <p class="io-meta">Required <span aria-label="Required">{{ !!operation.requestBody.required }}</span></p>
            </template>
            <p v-else class="io-note">This method has no request body.</p>
        </div>

        <div class="io-schema">
            <source-view v-if="content"
                :source="{ preview: { content: formatSchema(content.schema), contentType: 'application/json' }}"
                :deprecated="content.schema.deprecated"
                :hide-content-type="true"
                :line-links="false"
                :height="250" />
        </div>

        <div class="io-controls">
            <schema-controls v-if="content && operation.requestBody" :content="content" :contents="operation.requestBody.contents"
                label="Request content type" :validate-key="content.type" :name="name" @pick="pickedType = $event" />
        </div>
    </section>
</template>
