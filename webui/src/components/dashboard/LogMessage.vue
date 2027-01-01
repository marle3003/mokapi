<script setup lang="ts">
import { computed } from 'vue'

// A message that a script logged, with its URLs as links. The message may hold data that a client sent, so the
// template creates the links and everything stays text. No blanks inside the span, they would show up in the message.
const props = defineProps<{ message: string }>()

// split() with one capturing group puts the URLs at the odd indexes
const url = /(\b(?:https?:\/\/|www\.)[^\s<]+[^\s<.,:;"')\]\s])/i
const parts = computed(() => props.message.split(url))
</script>

<template>
    <span><template v-for="(part, i) in parts" :key="i"><a v-if="i % 2" :href="part" rel="noopener">{{ part }}</a><template v-else>{{ part }}</template></template></span>
</template>
