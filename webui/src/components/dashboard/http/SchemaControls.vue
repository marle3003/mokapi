<script setup lang="ts">
import SchemaExpand from '../SchemaExpand.vue'
import SchemaValidate from '../SchemaValidate.vue'

// What sits below the schema of a request body or a response: Expand, Example & Validate and the
// content type (a select if the body has several). The parent keeps the picked type as a key.
defineProps<{
    content: HttpMediaType
    contents: HttpMediaType[]
    // names the content type for assistive technology: "Request content type"
    label: string
    // a new key starts the validation again, e.g. for another status code
    validateKey: string
    // the name of the data in the validator, and the path parameters of an example
    name?: string
    example?: { path: string[] }
}>()

defineEmits<{ pick: [type: string] }>()
</script>

<template>
    <schema-expand :schema="content.schema" />
    <schema-validate :key="validateKey" :source="{ preview: { content: '', contentType: content.type } }"
        :schema="{ schema: content.schema, format: 'application/vnd.oai.openapi+json;version=3.0.0' }" :name="name" :example="example" />
    <select v-if="contents.length > 1" class="form-select form-select-sm" :aria-label="label"
        :value="content.type" @change="$emit('pick', ($event.target as HTMLSelectElement).value)">
        <option v-for="c in contents" :key="c.type">{{ c.type }}</option>
    </select>
    <span v-else class="io-type" :aria-label="label">{{ content.type }}</span>
</template>
