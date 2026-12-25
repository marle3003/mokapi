<script setup lang="ts">
import DetailSection from '../DetailSection.vue'
import ValidationErrorsTable from './message/ValidationErrorsTable.vue'

defineProps<{
    channel?: WebsocketChannel
    validationErrors: Record<string, string>
    value?: string
}>()
</script>

<template>
    <detail-section title="Validation Errors">
        <validation-errors-table :channel="channel" :validation-errors="validationErrors" :value="value" />
    </detail-section>
</template>
