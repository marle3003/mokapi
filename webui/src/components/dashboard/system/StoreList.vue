<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { formatBinaryBytes } from '@/composables/binary-bytes'
import { protocolLabel } from '@/composables/search'
import { selectionKey, storeLabel, type ApiSelection, type StoreSelection, type SystemSelection } from '@/composables/system-sides'
import type { StoreEntries } from '@/composables/system-memory'
import { useEntryFocus } from '@/composables/use-entry-focus'
import { useSystemLinks } from '@/composables/use-system-links'

// The list of the System view on the left: Overview, the APIs by the size of their events, the stores without an API and the
// default size, one line each with a thin bar relative to the largest. The frame keeps the scroll position and the entry that
// has the focus (`v-model`), because this list is mounted again when the left side comes back.
const props = defineProps<{
  entries: StoreEntries
  // the number of events that the default size keeps
  defaultSize: number
  // whether the overview has a warning to show
  warning: boolean
  // what the right side shows
  current: SystemSelection
}>()

// the click on Overview: where there is room for one side only, the right side then shows the overview
const emit = defineEmits<{ overview: [] }>()

const scrollTop = defineModel<number>('scrollTop')
const focused = defineModel<string | undefined>('focused')

const links = useSystemLinks()

interface Row {
  key: string
  selection: ApiSelection | StoreSelection | { kind: 'overview' }
  name: string
  // the protocol, if another API has the same name
  protocol?: string
  // the text on the right
  size: string
  // the thin bar below the name, 0 to 1
  share?: number
}

const overviewRow = computed<Row>(() => ({ key: selectionKey({ kind: 'overview' }), selection: { kind: 'overview' }, name: 'Overview', size: 'total and search index' }))
const defaultRow = computed<Row>(() => ({
  key: selectionKey({ kind: 'store', store: 'default' }),
  selection: { kind: 'store', store: 'default' },
  name: storeLabel('default'),
  size: `${props.defaultSize.toLocaleString('en')} events`,
}))

// Two APIs of different protocols can have the same name, then the protocol tells them apart.
const sharedNames = computed(() => {
  const names = props.entries.apis.map(entry => entry.label)
  return new Set(names.filter((name, i) => names.indexOf(name) !== i))
})

function rowsOf(entries: StoreEntries['apis']): Row[] {
  return entries.map(entry => ({
    key: selectionKey(entry.selection),
    selection: entry.selection,
    name: entry.label,
    ...(entry.type && sharedNames.value.has(entry.label) ? { protocol: protocolLabel(entry.type) } : {}),
    size: entry.events > 0 ? formatBinaryBytes(entry.bytes) : 'no events',
    share: entry.share,
  }))
}

const groups = computed(() => [
  { heading: 'APIs', hint: 'size of the events', rows: rowsOf(props.entries.apis) },
  { heading: 'Without an API', hint: undefined, rows: rowsOf(props.entries.withoutApi) },
  { heading: 'Default', hint: undefined, rows: [defaultRow.value] },
].filter(group => group.rows.length > 0))

const currentKey = computed(() => selectionKey(props.current))
const allKeys = computed(() => [overviewRow.value, ...groups.value.flatMap(group => group.rows)].map(row => row.key))
// The Tab key stops at the selected entry, or at Overview, and the arrow keys move from there.
const tabStop = computed(() => allKeys.value.includes(currentKey.value) ? currentKey.value : overviewRow.value.key)

const scroller = useTemplateRef<HTMLElement>('scroller')
const { onScroll, onKeydown, onFocusout } = useEntryFocus(scroller, scrollTop, focused, () => currentKey.value)
</script>

<template>
  <div class="entry-list store-list">
    <div ref="scroller" class="entry-scroll" @scroll="onScroll" @keydown="onKeydown" @focusout="onFocusout">
      <ul class="entry-rows" aria-label="Overview">
        <li class="entry" :class="{ current: currentKey === overviewRow.key }">
          <router-link class="entry-link" :to="links.to(overviewRow.selection)" :data-entry="overviewRow.key"
            :aria-current="currentKey === overviewRow.key ? 'page' : undefined"
            :tabindex="tabStop === overviewRow.key ? 0 : -1" @focus="focused = overviewRow.key" @click="emit('overview')">
            <span class="store-line">
              <span class="entry-name">{{ overviewRow.name }}</span>
              {{ ' ' }}
              <span v-if="warning" class="store-warning">1 warning</span>
              <span v-else class="entry-count">{{ overviewRow.size }}</span>
            </span>
          </router-link>
        </li>
      </ul>

      <template v-for="group in groups" :key="group.heading">
        <h3 class="entry-group">
          {{ group.heading }}
          <span v-if="group.hint" class="store-group-hint">{{ group.hint }}</span>
        </h3>
        <ul class="entry-rows" :aria-label="group.heading">
          <li v-for="row in group.rows" :key="row.key" class="entry" :class="{ current: currentKey === row.key }">
            <router-link class="entry-link" :to="links.to(row.selection)" :data-entry="row.key"
              :aria-current="currentKey === row.key ? 'page' : undefined"
              :tabindex="tabStop === row.key ? 0 : -1" @focus="focused = row.key">
              <span class="store-line">
                <span class="entry-name">
                  {{ row.name }}
                  <span v-if="row.protocol" class="store-protocol">{{ row.protocol }}</span>
                </span>
                {{ ' ' }}
                <span class="entry-count">{{ row.size }}</span>
              </span>
              <span v-if="row.share !== undefined" class="store-bar" aria-hidden="true"><span v-if="row.share > 0" :style="{ width: `${row.share * 100}%` }"></span></span>
            </router-link>
          </li>
        </ul>
      </template>
    </div>
  </div>
</template>
