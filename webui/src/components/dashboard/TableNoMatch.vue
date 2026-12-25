<script setup lang="ts">
import StateMessage from './StateMessage.vue'

// What a table says when the text filter matches no row, see `useTableFilter`.
defineProps<{
    text: string
}>()

defineEmits<{ clear: [] }>()
</script>

<template>
    <state-message :title="`No match for &quot;${text}&quot;`">
        <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('clear')">Clear filter</button>
    </state-message>
</template>
