<script setup lang="ts">
import { computed, nextTick, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import type { ListPosition } from '@/composables/service-sides'
import type { ServiceTab } from '@/composables/service-tabs'
import { memoryWarning, storeEntries } from '@/composables/system-memory'
import { selectionKey, systemSidesOf, type ApiSelection, type StoreSelection, type SystemSides } from '@/composables/system-sides'
import { useSystemData } from '@/composables/use-system-data'
import { useSystemLinks } from '@/composables/use-system-links'
import { useSystemUptime } from '@/composables/use-system-uptime'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import ServiceTabs from '../ServiceTabs.vue'
import TwoSides from '../TwoSides.vue'
import DetailSide from '../service/DetailSide.vue'
import MemoryOverview from './MemoryOverview.vue'
import StartupValues from './StartupValues.vue'
import StoreDetail from './StoreDetail.vue'
import StoreList from './StoreList.vue'
import SystemHeader from './SystemHeader.vue'

// The System view: the memory of Mokapi and how it was started, on two sides like a service (see `TwoSides`). On the left the header,
// the tabs Memory and Startup and the list of the event stores, on the right the overview, an API or the default size. The Startup
// values use the full width below the tabs. One view stays mounted for every address of it (see `viewKey`), so the list keeps its
// scroll position and focus, and what the user typed stays while they look at another API or the data is loaded again.
const route = useRoute()
const router = useRouter()
const links = useSystemLinks()

// the address of the view, none of it for a moment when the route is on its way to another page
const noSelection: SystemSides = { tab: 'memory', selection: { kind: 'overview' } }
const sides = computed(() => systemSidesOf(route) ?? noSelection)
const tab = computed(() => sides.value.tab)
const selection = computed(() => sides.value.selection)

// Only the data of the open tab is loaded, on open, with Refresh and with `?refresh=<seconds>`. The header, Refresh and the notice
// follow the tab that is open.
const memorySide = useSystemData<SystemMemory>(() => tab.value === 'memory', dashboard => dashboard.getSystemMemory())
const startupSide = useSystemData<StartupReport>(() => tab.value === 'startup', dashboard => dashboard.getSystemConfig())
const memory = memorySide.data
const startup = startupSide.data
const open = computed(() => tab.value === 'memory' ? memorySide : startupSide)
const loadState = computed(() => open.value.loadState.value)
const loadedAt = computed(() => open.value.loadedAt.value)
const retry = () => open.value.retry()
const subject = computed(() => tab.value === 'memory' ? 'memory' : 'startup values')
const hasData = computed(() => (tab.value === 'memory' ? memory.value : startup.value) !== null)

const uptime = useSystemUptime()

const entries = computed(() => memory.value ? storeEntries(memory.value) : undefined)
const warning = computed(() => memory.value !== null && memoryWarning(memory.value) !== undefined)

const tabs = computed<ServiceTab[]>(() => [
  { id: 'memory', label: 'Memory', to: links.to({ kind: 'overview' }) },
  { id: 'startup', label: 'Startup', to: links.startup() },
])

const showSides = computed(() => tab.value === 'memory' && memory.value !== null)
const showOverview = computed(() => selection.value.kind === 'overview')

// With little room the user can ask for the overview, which is the address of the list: it has no history step of its own. Another
// selection or tab ends that.
const askedOverview = ref(false)
watch([() => selectionKey(selection.value), tab], () => { askedOverview.value = false })
const detailWanted = computed(() => !showOverview.value || askedOverview.value)

// where the list keeps its scroll position and its focus while it isn't mounted
const position = reactive<ListPosition>({})

// What the user entered as a new size, by the key of the API: it stays while they look at another one, and while the data is loaded again.
const enteredSizes = reactive<Record<string, string>>({})

// The warning leads to the size of the API that grows the most, with the focus in the field for the new size.
const storeDetail = useTemplateRef<InstanceType<typeof StoreDetail>>('storeDetail')
async function changeSize(target: ApiSelection | StoreSelection) {
  await router.push(links.to(target))
  await nextTick()
  storeDetail.value?.focusNewSize()
}

async function back() {
  if (askedOverview.value) {
    askedOverview.value = false
  } else {
    await router.push(links.to({ kind: 'overview' }))
  }
}
</script>

<template>
  <two-sides :split="showSides" :detail-wanted="detailWanted" list-label="System">
    <!-- a failed reload keeps the old data, the notice sits above it. Without data the notice takes its place below the tabs. -->
    <template v-if="loadState.status === 'failed' && hasData" #notice>
      <service-load-notice :state="loadState" :subject="subject" has-service @retry="retry()" />
    </template>

    <template #list="{ single }">
      <system-header :uptime="uptime" :loaded-at="loadedAt" @refresh="retry()" />
      <service-tabs :tabs="tabs" label="Memory and startup" :active="tab">
        <!-- Loading and load failed take the full width in the pane while there is no data and so `showSides` is false. -->
        <template #memory>
          <service-load-notice v-if="!memory" :state="loadState" :subject="subject" @retry="retry()" />
          <store-list v-if="memory && entries" v-model:scroll-top="position.scrollTop" v-model:focused="position.focused"
            :entries="entries" :default-size="memory.eventStores.default.size" :warning="warning" :current="selection"
            @overview="askedOverview = single" />
        </template>
        <template #startup>
          <service-load-notice v-if="!startup" :state="loadState" :subject="subject" @retry="retry()" />
          <startup-values v-else :report="startup" />
        </template>
      </service-tabs>
    </template>

    <template #detail="{ single }">
      <detail-side :label="showOverview ? 'Overview' : 'Event store'" :entry-key="showOverview ? undefined : selectionKey(selection)"
        :back-label="single ? 'Event stores' : undefined" @back="back">
        <template v-if="memory">
          <memory-overview v-if="selection.kind === 'overview'" :memory="memory" @change-size="changeSize" />
          <store-detail v-else ref="storeDetail" v-model:size="enteredSizes[selectionKey(selection)]" :memory="memory" :selection="selection" />
        </template>
      </detail-side>
    </template>
  </two-sides>
</template>
