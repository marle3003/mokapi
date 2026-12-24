<script setup lang="ts">
const props = defineProps<{
    title: string
    value?: string | number
    additional?: string
    additionalLabel?: string
    live?: "off" | "assertive" | "polite" | undefined
}>()

const labelId = 'metric-'+props.title.replaceAll(' ', '-')
</script>

<template>
    <div class="card text-center">
        <div class="card-body">
            <div class="card-title" :id="labelId">{{ title }}</div>
            <div class="card-text metric-value" role="status" :aria-live="live" :aria-labelledby="labelId">
                <slot name="value">{{ value }}</slot>
            </div>
            <div class="card-additional" v-if="additional" :aria-label="additionalLabel">{{ additional }}</div>
        </div>
    </div>
</template>
