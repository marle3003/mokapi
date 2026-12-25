<script setup lang="ts">
import { useId } from 'vue'

// One fact of a detail view: a small label with its value below it, the value is named by the label.
// The markup is the one the facts of the detail panels have (`.col`, `p.label`), so that a header holds both.
defineProps<{
    label: string
}>()

const labelId = useId()
</script>

<template>
    <div class="col">
        <p :id="labelId" class="label">{{ label }}</p>
        <p :aria-labelledby="labelId"><slot /></p>
    </div>
</template>
