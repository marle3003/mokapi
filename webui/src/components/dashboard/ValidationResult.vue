<script setup lang="ts">
import { computed } from 'vue'

// An entry of a validation result: a list, a violation (maybe with nested errors) or a plain text.
// The texts quote the validated data, therefore they are never rendered as HTML.
const props = defineProps<{ result: unknown }>()

const violation = computed(() => props.result !== null && typeof props.result === 'object'
    ? props.result as { schema: string, message: string, errors?: unknown }
    : undefined)
</script>

<template>
    <ul v-if="Array.isArray(result)">
        <li v-for="(item, index) in result" :key="index"><ValidationResult :result="item" /></li>
    </ul>
    <template v-else-if="violation">{{ violation.schema }}: {{ violation.message }}<ValidationResult v-if="Array.isArray(violation.errors)" :result="violation.errors" /></template>
    <template v-else>{{ result }}</template>
</template>
