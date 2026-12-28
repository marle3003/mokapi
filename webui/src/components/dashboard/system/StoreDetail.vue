<script lang="ts">
import type { ApiSelection, StoreSelection } from '@/composables/system-sides'

// what the right side can show: an API, stores without an API or the default size, or an address that names none
export type StoreDetailSelection = ApiSelection | StoreSelection | { kind: 'unknown' }
</script>

<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { formatBinaryBytes as bytes } from '@/composables/binary-bytes'
import { protocolLabel } from '@/composables/search'
import { findEntry, groupsOnDefaultSize, storeEntries, storeNoun, storesOf, storesWhenFull } from '@/composables/system-memory'
import { useSystemLinks } from '@/composables/use-system-links'
import StateMessage from '../StateMessage.vue'
import TypeBadge from '../TypeBadge.vue'
import ChangeSize from './ChangeSize.vue'
import StoreTable from './StoreTable.vue'

// The right side of the System view for an API, for the stores without an API or for the default size: what its events use now and when full,
// how to change the size, and what each of its paths, topics or jobs uses.
const props = defineProps<{
  memory: SystemMemory
  selection: StoreDetailSelection
}>()

// what the user entered as the new size of this API, which stays while they look at another one
const entered = defineModel<string>('size')

const links = useSystemLinks()
const changeSize = useTemplateRef<InstanceType<typeof ChangeSize>>('changeSize')

const isDefault = computed(() => props.selection.kind === 'store' && props.selection.store === 'default')
const entries = computed(() => storeEntries(props.memory))
const entry = computed(() => findEntry(entries.value, props.selection))

// the size an API has now is the one of its groups, they only differ for the jobs, which have no entry of their own
const sizeOfEntry = computed(() => entry.value?.groups[0])

const whenFull = computed(() => storesWhenFull(storesOf(entry.value?.groups ?? [])))

const noun = computed(() => entry.value ? storeNoun(entry.value) : undefined)
const maximumPer = computed(() => entry.value?.type === 'http' ? 'path' : noun.value)

// Two APIs of different protocols with the same name share the entry of the config file.
const alsoApplies = computed(() => entry.value?.type === undefined ? [] : entries.value.apis
  .filter(other => other !== entry.value && other.label === entry.value!.label)
  .map(other => other.type!))

const defaultApis = computed(() => entries.value.apis.filter(api => api.groups.every(group => group.sizeFrom.entry !== 'api')).length)

function focusNewSize() {
  changeSize.value?.focus()
}
defineExpose({ focusNewSize })
</script>

<template>
  <div class="system-detail">
    <template v-if="isDefault">
      <h2 class="system-detail-title">Default size</h2>
      <p class="system-explain">For every API without its own entry, and for jobs, logs and outgoing HTTP requests.</p>
      <change-size ref="changeSize" v-model="entered" name="default" :current="memory.eventStores.default"
        :groups="groupsOnDefaultSize(memory)" :default-apis="defaultApis" />
    </template>

    <state-message v-else-if="!entry || !sizeOfEntry" title="Event store not found">
      <p>Mokapi has no event store at this address. The API may have been removed or renamed. Pick another one from the list.</p>
    </state-message>

    <template v-else>
      <div class="system-detail-head">
        <h2 class="system-detail-title">{{ entry.label }}</h2>
        <type-badge v-if="entry.type" :type="protocolLabel(entry.type)" />
      </div>
      <dl class="system-facts">
        <div>
          <dt>Size</dt>
          <dd><b>{{ entry.events > 0 ? `≈ ${bytes(entry.bytes)}` : '0 B' }}</b></dd>
        </div>
        <div>
          <dt>When full</dt>
          <dd v-if="whenFull !== undefined"><b>at least ≈ {{ bytes(whenFull) }}</b></dd>
          <dd v-else class="system-note">unknown without events</dd>
        </div>
        <div>
          <dt>Events</dt>
          <dd><b>{{ entry.events.toLocaleString('en') }}</b></dd>
        </div>
        <div>
          <dt>Maximum</dt>
          <dd><b>{{ sizeOfEntry.size.toLocaleString('en') }}</b><template v-if="maximumPer"> per {{ maximumPer }}</template></dd>
        </div>
      </dl>

      <change-size v-if="entry.type" ref="changeSize" v-model="entered" :name="entry.label" :current="sizeOfEntry" :groups="entry.groups"
        :api-type="entry.type" :also-applies="alsoApplies" />
      <p v-else class="system-explain">
        This store uses the default size.
        <router-link class="system-link" :to="links.to({ kind: 'store', store: 'default' })">Change default size</router-link>
      </p>

      <store-table v-if="noun" :entry="entry" :noun="noun" />
    </template>
  </div>
</template>
