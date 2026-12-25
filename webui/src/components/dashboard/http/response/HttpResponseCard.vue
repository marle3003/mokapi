<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { usePrettyHttp } from '@/composables/http'
import { orderedResponses, pickByKey, statusKey } from '@/composables/http-operation'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { useMarkdown } from '@/composables/markdown'
import HeaderTable from './HeaderTable.vue'
import SchemaControls from '../SchemaControls.vue'
import SourceView from '../../SourceView.vue'

// The responses of an operation: a button per status code in the row of the title, then the
// description and the schema of the shown one with the controls below it. It is a section of the
// grid that puts it beside the request body, see `.io-grid` in dashboard.css.
const props = defineProps<{
    path: string,
    operation: HttpOperation
}>()

const { formatStatusCode, getClassByStatusCode } = usePrettyHttp()
const { formatSchema } = usePrettyLanguage()
const titleId = useId()

const responses = computed(() => orderedResponses(props.operation.responses))

// What the user picked is kept as keys: the objects are new after every reload of the service.
const pickedStatus = ref<string>()
const pickedTypes = reactive<Record<string, string>>({})

const response = computed(() => pickByKey(responses.value, statusKey, pickedStatus.value))
const status = computed(() => response.value ? statusKey(response.value) : undefined)
const content = computed(() => pickByKey(response.value?.contents, c => c.type, status.value ? pickedTypes[status.value] : undefined))

const description = computed(() => useMarkdown(response.value?.description ?? '').content)
const examplePath = computed(() => props.path.split('/').reverse().filter(x => x.startsWith('{')))

function pickType(type: string) {
    pickedTypes[status.value!] = type
}
</script>

<template>
    <section class="io-section" :aria-labelledby="titleId">
        <div class="io-title">
            <h2 :id="titleId">Response</h2>
            <div v-if="responses.length > 0" class="io-buttons" role="group" aria-label="Response status">
                <button v-for="r in responses" :key="statusKey(r)" type="button" class="badge status-code"
                    :class="[getClassByStatusCode(statusKey(r)), { active: statusKey(r) === status }]"
                    :aria-pressed="statusKey(r) === status" @click="pickedStatus = statusKey(r)">{{ formatStatusCode(statusKey(r)) }}</button>
            </div>
        </div>

        <div class="io-info">
            <div v-if="response" class="description" aria-label="Response body description" v-html="description"></div>
            <p v-if="response && !content" class="io-note">This response has no body.</p>
            <p v-else-if="!response" class="io-note">This method defines no responses.</p>
        </div>

        <div class="io-schema">
            <source-view v-if="content" :key="`${status} ${content.type}`"
                :source="{ preview: { content: formatSchema(content.schema), contentType: 'application/json' }}"
                :deprecated="content.schema.deprecated"
                :hide-content-type="true"
                :line-links="false"
                :height="250" />
        </div>

        <div class="io-controls">
            <schema-controls v-if="response && content" :content="content" :contents="response.contents"
                label="Response content type" :validate-key="`${status} ${content.type}`" :example="{ path: examplePath }" @pick="pickType" />
        </div>

        <div v-if="response?.headers" class="io-extra">
            <h3 class="io-subtitle">Headers</h3>
            <header-table :headers="response.headers" />
        </div>
    </section>
</template>
