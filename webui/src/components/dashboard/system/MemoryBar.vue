<script setup lang="ts">
import { computed } from 'vue'
import { formatBinaryBytes } from '@/composables/binary-bytes'
import { memoryBar, type BarSegmentId } from '@/composables/system-memory'

// The memory in one bar: the event stores, the rest of the Go heap, what lies outside of it and what is free up to the limit. The bar is
// a picture for the eye, the legend below it has every part as text and the bar has them as its name for a screen reader.
const props = defineProps<{ memory: SystemMemory }>()

const parts: Record<BarSegmentId, { label: string, hint?: string, estimate?: boolean }> = {
  events: { label: 'Event stores', estimate: true },
  rest: { label: 'Rest of the Go heap', hint: 'specs, scripts, Kafka records, mails, search index' },
  outside: { label: 'Outside the Go heap' },
  free: { label: 'Free' },
}

const segments = computed(() => memoryBar(props.memory).segments.map(segment => ({
  ...segment,
  ...parts[segment.id],
  size: `${parts[segment.id].estimate ? '≈ ' : ''}${formatBinaryBytes(segment.bytes)}`,
})))
const description = computed(() => segments.value.map(segment => `${segment.label} ${segment.size}`).join(', '))
</script>

<template>
  <div class="system-memory-bar">
    <div class="system-bar" role="img" :aria-label="description">
      <span v-for="segment in segments" :key="segment.id" class="system-bar-part" :class="`is-${segment.id}`"
        :style="{ width: `${segment.share * 100}%` }"></span>
    </div>
    <ul class="system-legend">
      <li v-for="segment in segments" :key="segment.id">
        <span class="system-bar-swatch" :class="`is-${segment.id}`" aria-hidden="true"></span>
        {{ segment.label }} <b>{{ segment.size }}</b>
        {{ ' ' }}
        <span v-if="segment.hint" class="system-note">{{ segment.hint }}</span>
      </li>
    </ul>
  </div>
</template>
