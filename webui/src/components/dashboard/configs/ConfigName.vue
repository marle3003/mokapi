<script setup lang="ts">
import { computed } from 'vue'

// The name or path of a file or folder. Such a name has no spaces, so a long one breaks after a separator or before
// a capital instead of in the middle of a word.
const props = defineProps<{ name: string }>()

const parts = computed(() => props.name.split(/(?<=[/._-])|(?<=[a-z\d])(?=[A-Z])/))
</script>

<template>
    <template v-for="(part, i) in parts" :key="i">{{ part }}<wbr v-if="i < parts.length - 1"></template>
</template>
