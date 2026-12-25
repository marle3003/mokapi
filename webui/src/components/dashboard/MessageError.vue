<script setup lang="ts">
import DetailSection from './DetailSection.vue'

defineProps<{ error: string }>()
</script>

<template>
    <detail-section title="Error">
        <div class="alert alert-danger mb-0" role="alert">{{ error }}</div>
    </detail-section>
</template>
