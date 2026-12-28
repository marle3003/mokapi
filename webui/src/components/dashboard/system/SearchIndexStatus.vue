<script setup lang="ts">
import { computed, ref } from 'vue'
import { formatBinaryBytes } from '@/composables/binary-bytes'

// The search index in one line: its state, where it is, how many documents it has and how large it is on disk. The hint below says how to move
// it, turn it off or on, and that a directory in memory counts towards the limit of the container.
const props = defineProps<{ index: SearchIndexStatus }>()

const states: Record<SearchIndexStatus['state'], string> = { ready: 'Ready', building: 'Building', off: 'Off', failed: 'Failed' }

const place = computed(() => props.index.inMemory ? 'In memory, part of the Go heap' : props.index.location)
const details = computed(() => {
  const { state, reason, documents, bytes, inMemory } = props.index
  switch (state) {
    case 'off':
      return ['The dashboard has no search and the index uses no memory']
    case 'failed':
      return [reason ?? 'The index could not be opened']
    case 'building':
      return [place.value, 'the number of documents and the size follow when it is ready']
    default:
      return [
        place.value,
        documents !== undefined ? `${documents.toLocaleString('en')} documents` : undefined,
        !inMemory && bytes !== undefined ? `${formatBinaryBytes(bytes)} on disk` : undefined,
      ]
  }
})

const hintOpen = ref(false)
</script>

<template>
  <section class="system-search-index" aria-label="Search index">
    <h3 class="system-section">Search index</h3>
    <p class="system-index-line">
      <span>
        <b :class="{ 'system-failed': index.state === 'failed' }">{{ states[index.state] }}</b>
        {{ ' ' }}
        <span class="system-note">{{ details.filter(Boolean).join(' · ') }}</span>
      </span>
      {{ ' ' }}
      <button type="button" class="system-link" :aria-expanded="hintOpen" @click="hintOpen = !hintOpen">
        {{ index.state === 'off' ? 'Turn it on' : 'Move or turn off' }}
      </button>
    </p>
    <div v-if="hintOpen" class="system-hint">
      <template v-if="index.state === 'off'">
        <p>Turn it on with</p>
        <pre><code>--api-search-enabled true</code></pre>
      </template>
      <template v-else>
        <p>Move it to another directory, for example a volume:</p>
        <pre><code>--api-search-index-path /data/index</code></pre>
        <p>Turn it off:</p>
        <pre><code>--api-search-enabled false</code></pre>
        <p>In Kubernetes an <code>emptyDir</code> with <code>medium: Memory</code> counts towards the container limit.</p>
      </template>
    </div>
  </section>
</template>
