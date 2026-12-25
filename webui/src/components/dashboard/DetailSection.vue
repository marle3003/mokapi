<script setup lang="ts">
import { useId } from 'vue'

// A part of a detail view below its header (the Value of a message, the Members of a group): a left-aligned
// title, the content below it. Hairlines and spacing separate the parts, there is no card.
defineProps<{
    title: string
    // what to say instead of the content when there is nothing to show: "This message has no headers."
    empty?: string
}>()

const titleId = useId()
</script>

<template>
    <section class="detail-section" :aria-labelledby="titleId">
        <h2 :id="titleId" class="detail-section-title">{{ title }}</h2>
        <p v-if="empty" class="detail-empty">{{ empty }}</p>
        <slot v-else />
    </section>
</template>
