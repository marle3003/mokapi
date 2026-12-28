<script setup lang="ts">
import { computed, ref } from 'vue'
import { countOf } from '@/composables/count-text'
import { formatBinaryBytes as bytes } from '@/composables/binary-bytes'
import { storeRows, storesOf, storeWhenFull, type StoreEntry, type StoreNoun } from '@/composables/system-memory'

// The paths, webhooks, topics or jobs of an entry with the estimated size of their events, largest first. The ones without events are one
// line that opens, and more than 20 with events are cut after the largest, so that a large API does not push everything else away.
const props = defineProps<{ entry: StoreEntry, noun: StoreNoun }>()

const shownAtFirst = 20

const rows = computed(() => storeRows({ stores: storesOf(props.entry.groups) }))
const showAll = ref(false)
const shown = computed(() => showAll.value ? rows.value.withEvents : rows.value.withEvents.slice(0, shownAtFirst))
const emptyOpen = ref(false)

const columns: Record<StoreNoun, string> = { path: 'Path or webhook', topic: 'Topic', channel: 'Channel', job: 'Job' }
// A path and a webhook share the size of an API: say what is there, so that the number agrees with the text above.
const emptyLabel = computed(() => {
  const kinds = new Set(rows.value.withoutEvents.map(store => store.kind))
  const mixed = props.noun === 'path' && kinds.has('path') && kinds.has('webhook')
  const onlyWebhooks = props.noun === 'path' && !kinds.has('path') && kinds.has('webhook')
  const count = rows.value.withoutEvents.length
  const what = mixed ? countOf(count, 'path or webhook', 'paths or webhooks') : countOf(count, onlyWebhooks ? 'webhook' : props.noun)
  return `${what} without events`
})

// the events of an API that belong to no path, topic or job have no name of their own
const unnamed: Record<string, string> = { http: 'Requests without a path', mail: 'Mails' }
function nameOf(store: EventStoreUsage): string {
  return store.name ?? unnamed[props.entry.type ?? ''] ?? 'Events'
}
const kindNotes: Partial<Record<EventStoreUsage['kind'], string>> = { webhook: 'webhook', stream: 'stream messages' }
</script>

<template>
  <section class="system-stores">
    <h3 class="system-section">{{ noun[0].toUpperCase() + noun.slice(1) }}s</h3>
    <p v-if="rows.withEvents.length === 0" class="system-note">No events yet, so the size when full is unknown.</p>
    <table v-else class="table dataTable system-store-table">
      <thead>
        <tr>
          <th scope="col">{{ columns[noun] }}</th>
          <th scope="col" class="num col-events">Events</th>
          <th scope="col" class="num col-events">Maximum</th>
          <th scope="col" class="num">Size</th>
          <th scope="col" class="num">When full</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(store, i) in shown" :key="`${store.kind}/${store.name ?? ''}/${i}`">
          <td class="system-store-name">
            {{ nameOf(store) }}
            <span v-if="kindNotes[store.kind]" class="system-note">{{ kindNotes[store.kind] }}</span>
            {{ ' ' }}
            <span class="system-events-below">{{ store.events.toLocaleString('en') }} of {{ store.max.toLocaleString('en') }} events</span>
          </td>
          <td class="num col-events">{{ store.events.toLocaleString('en') }}</td>
          <td class="num col-events">{{ store.max.toLocaleString('en') }}</td>
          <td class="num">{{ bytes(store.bytes) }}</td>
          <td class="num">{{ bytes(storeWhenFull(store)!) }}</td>
        </tr>
      </tbody>
    </table>
    <p v-if="!showAll && rows.withEvents.length > shownAtFirst" class="system-more">
      <button type="button" class="system-link" @click="showAll = true">Show all {{ rows.withEvents.length.toLocaleString('en') }}</button>
    </p>
    <div v-if="rows.withoutEvents.length > 0" class="system-empty-stores">
      <button type="button" class="system-link" :aria-expanded="emptyOpen" @click="emptyOpen = !emptyOpen">
        <i class="bi" :class="emptyOpen ? 'bi-chevron-down' : 'bi-chevron-right'" aria-hidden="true"></i> {{ emptyLabel }}
      </button>
      <ul v-if="emptyOpen">
        <li v-for="store in rows.withoutEvents" :key="`${store.kind}/${store.name ?? ''}`">{{ nameOf(store) }}</li>
      </ul>
    </div>
  </section>
</template>
