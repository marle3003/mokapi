<script setup lang="ts">
import { computed } from 'vue'
import { maskedParts } from '@/composables/startup-values'

// A value of the startup report. Mokapi hides secrets: the bullets are for the eyes, a screen reader hears that something is hidden. A value
// that Mokapi changed without a bullet (an inline config is only counted) says so after it.
const props = defineProps<{
  value: string
  // Mokapi hid something of the value
  secret?: boolean
}>()

const parts = computed(() => maskedParts(props.value))
const hasMask = computed(() => parts.value.some(part => part.masked))
</script>

<template>
  <span v-if="value === ''" class="startup-empty">empty</span>
  <template v-else>
    <template v-for="(part, i) in parts" :key="i">
      <span v-if="part.masked" class="startup-masked" title="Hidden by Mokapi">
        <span aria-hidden="true">{{ part.text }}</span><span class="visually-hidden">{{ ' hidden by Mokapi' }}</span>
      </span>
      <template v-else>{{ part.text }}</template>
    </template>
    <span v-if="secret && !hasMask" class="startup-hidden">{{ ' hidden by Mokapi' }}</span>
  </template>
</template>
