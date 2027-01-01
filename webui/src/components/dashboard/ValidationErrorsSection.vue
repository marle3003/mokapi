<script setup lang="ts">
import DetailSection from './DetailSection.vue'
import ValidationErrors from './ValidationErrors.vue'
import { validationTitle } from '@/composables/validation-errors'

// The violations of an event as a part of a full view, titled with their number
defineProps<{ errors: ValidationError[], total?: number }>()
</script>

<template>
    <detail-section :title="validationTitle(errors, 'Error', total)">
        <validation-errors :errors="errors" :total="total" />
    </detail-section>
</template>
