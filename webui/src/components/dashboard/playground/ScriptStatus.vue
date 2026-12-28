<script setup lang="ts">
import type { DraftStatus } from '@/composables/playground-drafts'

// The state of a script in a word. The dot is only a decoration, the word carries the meaning.
defineProps<{ status: DraftStatus }>()
</script>

<template>
    <span class="script-status" :class="`is-${status}`"><i aria-hidden="true"></i>{{ status === 'error' ? 'failed' : status }}</span>
</template>
