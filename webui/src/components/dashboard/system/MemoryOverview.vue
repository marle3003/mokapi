<script setup lang="ts">
import { computed } from 'vue'
import { countOf } from '@/composables/count-text'
import { formatBinaryBytes as bytes } from '@/composables/binary-bytes'
import { memoryTotals, memoryWarning, storeEntries } from '@/composables/system-memory'
import type { ApiSelection, StoreSelection } from '@/composables/system-sides'
import { useSystemLinks } from '@/composables/use-system-links'
import MemoryBar from './MemoryBar.vue'
import SearchIndexStatus from './SearchIndexStatus.vue'

// The right side of the System view without a selection, in the order of what the user asks: does it fit (the warning), what uses the
// memory, what the event stores need now and when full, and the search index.
const props = defineProps<{ memory: SystemMemory }>()

// The warning has a button that leads to the size of the API that grows the most, so that the user can try a smaller one.
const emit = defineEmits<{ changeSize: [selection: ApiSelection | StoreSelection] }>()

const links = useSystemLinks()

const totals = computed(() => memoryTotals(props.memory))
const warning = computed(() => memoryWarning(props.memory))
const container = computed(() => props.memory.container)
const apis = computed(() => storeEntries(props.memory).apis)
const hasApis = computed(() => apis.value.length > 0)

// What the overview says while there is nothing to add up: the log and the jobs have events of their own, so only the APIs count
const emptyNote = computed(() => {
  if (!hasApis.value) {
    return 'No API loaded. Each API gets its own event stores as soon as Mokapi reads its file.'
  }
  return apis.value.every(api => api.events === 0)
    ? 'No events yet. Mokapi can estimate the size of an API as soon as it receives a request or a message.'
    : undefined
})

const apiName = computed(() => warning.value?.top?.group.name)
const sizeToChange = computed<ApiSelection | StoreSelection>(() => {
  const group = warning.value?.top?.group
  return group ? { kind: 'api', type: group.type, name: group.name ?? '' } : { kind: 'store', store: 'default' }
})

const storesWithoutEvents = computed(() => `${countOf(totals.value.emptyStores, 'store')} without events ${totals.value.emptyStores === 1 ? 'is' : 'are'} not counted.`)
</script>

<template>
  <div class="system-overview">
    <div v-if="warning" class="system-warning" role="status">
      <p class="system-warning-title">Event stores can outgrow the container</p>
      <p>With full event stores Mokapi needs at least ≈ {{ bytes(warning.needed) }}, the container limit is {{ bytes(warning.limit) }}.</p>
      <p v-if="warning.top" class="system-note">{{ apiName }} grows the most, to at least ≈ {{ bytes(warning.top.whenFull) }}. A smaller size or a higher limit solves it.</p>
      <p v-else class="system-note">Only stores without an API can grow. They use the default size, a smaller one or a higher limit solves it.</p>
      <button type="button" class="btn btn-outline-secondary btn-compact" @click="emit('changeSize', sizeToChange)">
        {{ warning.top ? `Change size of ${apiName}` : 'Change default size' }}
      </button>
    </div>

    <h3 class="system-section">What uses the memory</h3>
    <dl class="system-facts">
      <div v-if="container">
        <dt>Container</dt>
        <dd>
          <b>{{ bytes(container.usage) }}</b>
          <template v-if="container.limit !== undefined"> of {{ bytes(container.limit) }}</template>
          <span v-else class="system-note"> no limit</span>
        </dd>
      </div>
      <div>
        <dt>From the operating system</dt>
        <dd><b>{{ bytes(memory.go.system) }}</b></dd>
      </div>
      <div>
        <dt>Go heap</dt>
        <dd><b>{{ bytes(memory.go.heap) }}</b></dd>
      </div>
      <div v-if="memory.go.memoryLimit !== undefined">
        <dt>GOMEMLIMIT</dt>
        <dd><b>{{ bytes(memory.go.memoryLimit) }}</b></dd>
      </div>
    </dl>
    <memory-bar :memory="memory" />

    <h3 class="system-section">Event stores</h3>
    <p v-if="totals.whenFull !== undefined" class="system-headline">
      <b>≈ {{ bytes(totals.events) }}</b> now, <b>at least ≈ {{ bytes(totals.whenFull) }} when full</b>.
      <template v-if="totals.emptyStores > 0">{{ storesWithoutEvents }}</template>
    </p>
    <p class="system-note">Sizes are estimates of the recorded data and a little below the real usage.</p>
    <p v-if="emptyNote" class="system-note system-empty-note">{{ emptyNote }}</p>
    <p v-if="hasApis">
      <router-link class="btn btn-outline-secondary btn-compact" :to="links.to({ kind: 'store', store: 'default' })">Change default size</router-link>
    </p>

    <search-index-status :index="memory.searchIndex" />
  </div>
</template>
