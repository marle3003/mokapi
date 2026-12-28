<script setup lang="ts">
import { computed } from 'vue'
import { useSystemLinks } from '@/composables/use-system-links'

// The header of the System view on the left, above the tabs: the title that leads back to the overview, how long Mokapi has been
// running (the date it started on as a tooltip), the time of the last load and Refresh.
const props = defineProps<{
  // missing until the metrics have arrived
  uptime?: { text: string, since: string }
  // missing until the first answer
  loadedAt?: Date
}>()

defineEmits<{ refresh: [] }>()

const links = useSystemLinks()
const loaded = computed(() => props.loadedAt?.toLocaleTimeString('en-GB'))
</script>

<template>
  <div class="system-header">
    <h2 class="system-title"><router-link :to="links.to({ kind: 'overview' })">System</router-link></h2>
    <span v-if="uptime" class="system-uptime" :title="`Started ${uptime.since}`">Up {{ uptime.text }}</span>
    <span class="system-refresh">
      <span v-if="loaded" class="system-loaded">Loaded {{ loaded }}</span>
      <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('refresh')">
        <i class="bi bi-arrow-clockwise" aria-hidden="true"></i> Refresh
      </button>
    </span>
  </div>
</template>
