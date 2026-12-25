<script setup lang="ts">
import { splitTemplate } from '@/composables/channel'

// The name of a topic or channel template ("orders.{region}"), its parameters in color.
defineProps<{
    name: string
}>()
</script>

<template>
    <span class="channel-name">
        <template v-for="(part, i) in splitTemplate(name)" :key="i">
            <span v-if="part.param" class="param">{{ part.text }}</span>
            <template v-else>{{ part.text }}</template>
        </template>
    </span>
</template>
