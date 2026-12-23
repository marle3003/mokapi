<script setup lang="ts">
import { formatScriptName, isPlaygroundScript } from '@/composables/playground-script'
import PlaygroundBadge from './PlaygroundBadge.vue'

// The name of a script, with a badge for a script that runs from the dashboard playground
defineProps<{ name: string }>()
</script>

<template>
    {{ formatScriptName(name) }}<template v-if="isPlaygroundScript(name)">{{ ' ' }}<playground-badge /></template>
</template>
