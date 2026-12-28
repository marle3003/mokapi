<script setup lang="ts">
// What a delete leaves behind for a few seconds: the way back. The live region is always there, so that a screen reader announces
// the toast when it appears.
defineProps<{
    // the deleted script, undefined when there is nothing to bring back
    name?: string
}>()
defineEmits<{ undo: [] }>()
</script>

<template>
    <div class="undo-region" role="status" aria-live="polite">
        <div v-if="name" class="undo-toast">
            <span class="undo-text">{{ name }} deleted</span>
            <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('undo')">Undo</button>
        </div>
    </div>
</template>
