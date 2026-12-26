<script setup lang="ts">
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import ServiceLoadNotice from '@/components/dashboard/ServiceLoadNotice.vue'
import ServiceTabs from '@/components/dashboard/ServiceTabs.vue'
import DetailSide from './DetailSide.vue'
import LogRoleScope from './LogRoleScope.vue'
import ServiceHeader from './ServiceHeader.vue'
import { serviceRoute } from '@/composables/breadcrumb'
import type { LogRole } from '@/composables/log-role'
import { logTabOfEntry, sidesOf, type ListPosition } from '@/composables/service-sides'
import { activeTabId, tabHash, type ServiceTab } from '@/composables/service-tabs'
import { listWidth, useSidesRoom } from '@/composables/sides-room'
import { useCoveredDetail } from '@/composables/use-covering-panel'
import type { ServiceLoadState } from '@/composables/service'

// The frame of a service: header, tabs and list on the left, the selected entry or the overview on the right.
// It stays mounted while the user moves inside the service, only the right side is mounted again, and only for
// another entry. So the list keeps its filter, its scroll position and its focus.
//
// A view puts a service on it with
// - the tabs, and `sideTabs`, the ones that are a list with its entry beside it. The others show their content in
//   the full width (below the header and the tabs), the page scrolls as it always did
// - a slot per tab with the list of the tabs in `sideTabs`. It gets `position`, where the list keeps its scroll
//   position and focus, because the left side is gone while the right one has all the room
// - the slot `entry` for the selected entry, mounted again for another `entryKey`, and the slot `overview`
//   for the overview of the service, which the name of the service always leads to. A tab can have something
//   of its own on the right side without a selection (the calls of all webhooks): `idleLabels` names that
//   side and the slot `idle` fills it
// - `logTabs`, the tabs of `sideTabs` that are a log (see `LogRole`): the log on the left owns the selection and its
//   panel is on the right, the log in the entry on the right only opens a request. The tab of the log is active
//   for an entry with a selected request, and the log is filtered by that entry
// - the load state of the service: the frame shows loading, not found and load failed itself
const props = defineProps<{
    // the badge of the header: "HTTP"
    typeLabel: string
    serviceName?: string
    service?: { name: string }
    loadState: ServiceLoadState
    tabs: ServiceTab[]
    selectionKey: string
    sideTabs: string[]
    logTabs?: string[]
    // names the entry that the right side shows, the same entry keeps its view
    entryKey?: string
    // what the right side without a selection is called in a tab that has a side of its own there
    idleLabels?: Record<string, string>
}>()

defineEmits<{ retry: [] }>()

const route = useRoute()
const router = useRouter()
const frame = useTemplateRef<HTMLElement>('frame')
const { room } = useSidesRoom(frame)

const sides = computed(() => sidesOf(route))
const owns = (tab: string | undefined) => tab !== undefined && !!props.logTabs?.includes(tab)
// the log that the address shows, and whether a request of it is open: its panel is on the right
const logTab = computed(() => owns(sides.value?.logTab) ? sides.value!.logTab : undefined)
const selectedRequest = computed(() => logTab.value ? sides.value?.selection?.id : undefined)
const activeId = computed(() => activeTabId(route.hash, props.tabs, logTab.value ?? sides.value?.tab))
const activeLabel = computed(() => props.tabs.find(tab => tab.id === activeId.value)?.label)
const isSideTab = computed(() => activeId.value !== undefined && props.sideTabs.includes(activeId.value))
const hasEntry = computed(() => sides.value?.entry !== undefined)

// What the user asked the right side to show instead of the entry: the side of the tab (the link above the list
// with little room) or the overview of the service (its name). This is state of the frame, no address of its
// own and no step in the history.
const asked = ref<'tab' | 'service'>()
watch(() => [sides.value?.entry, activeId.value], () => { asked.value = undefined })

const tabSide = computed(() => asked.value !== 'service' && activeId.value !== undefined && props.idleLabels?.[activeId.value] !== undefined)
const idleLabel = computed(() => tabSide.value ? props.idleLabels![activeId.value!]! : 'Overview')

const single = computed(() => room.value !== undefined && room.value < 760)
const showEntry = computed(() => hasEntry.value && asked.value === undefined)
const rightWanted = computed(() => hasEntry.value || asked.value !== undefined || selectedRequest.value !== undefined)
const showDetail = computed(() => isSideTab.value && (!single.value || rightWanted.value))
const showList = computed(() => !isSideTab.value || !single.value || !rightWanted.value)

// The log on the left owns the open request, so it stays mounted below 760 px, where the left side is hidden: it owns the
// panel on the right and the keys.
const keepList = computed(() => showList.value || selectedRequest.value !== undefined)

// the logs in what the right side shows: an entry with a log of its own, or the calls that a tab has without a selection
const detailRole = computed<LogRole | undefined>(() => {
    const tab = showEntry.value ? logTabOfEntry(route) : tabSide.value ? activeId.value : undefined
    return owns(tab) ? 'opener' : undefined
})

// Closing the request leads back to the scroll position and the row in the entry that its panel covered.
useCoveredDetail(frame, selectedRequest)

// A tab of the service leaves an entry through the route of the service, see `useServiceTabs`
const serviceTarget = computed(() => props.service && sides.value
    ? serviceRoute(sides.value.type, props.service.name)
    : undefined)

// where the lists keep their scroll position and focus, one place per tab
const positions: Record<string, ListPosition> = Object.fromEntries(props.sideTabs.map(id => [id, reactive<ListPosition>({})]))

async function openOverview() {
    // the log stays on the left, an open request is closed
    if (selectedRequest.value !== undefined && serviceTarget.value) {
        await router.push({ ...serviceTarget.value, hash: tabHash(logTab.value!) })
    } else if (!isSideTab.value && serviceTarget.value) {
        await router.push({ ...serviceTarget.value, hash: tabHash(props.sideTabs[0]!) })
    }
    asked.value = 'service'
}

async function back() {
    if (asked.value) {
        asked.value = undefined
    } else if (serviceTarget.value) {
        await router.push({ ...serviceTarget.value, hash: tabHash(activeId.value!) })
    }
}

// the entry that is current is the one of the address again
function onListClick(event: MouseEvent) {
    if ((event.target as Element).closest('a.entry-link')) {
        asked.value = undefined
    }
}
</script>

<template>
    <div ref="frame" class="service-sides" :class="{ 'is-split': isSideTab, 'is-single': single }"
        :style="{ '--list-width': room === undefined ? undefined : `${listWidth(room)}px` }">
        <!-- the room is measured when the frame is mounted: nothing is mounted twice for the wrong width -->
        <template v-if="room !== undefined">
            <div v-if="loadState.status !== 'ready'" class="sides-notice">
                <service-load-notice :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="$emit('retry')" />
            </div>

            <div v-if="service" class="sides-body">
                <section v-if="keepList" v-show="showList" class="sides-left" :aria-label="service.name" @click="onListClick">
                    <service-header :type="typeLabel" :name="service.name" overview-link @overview="openOverview" />
                    <service-tabs :tabs="tabs" :selection-key="selectionKey" :active="logTab ?? sides?.tab"
                        :service-route="hasEntry ? serviceTarget : undefined" @select="asked = undefined">
                        <template v-for="tab in tabs" :key="tab.id" #[tab.id]>
                            <button v-if="single && sideTabs.includes(tab.id)" type="button" class="overview-link" @click="asked = 'tab'">
                                {{ idleLabels?.[tab.id] ?? 'Overview' }} <i class="bi bi-arrow-right" aria-hidden="true"></i>
                            </button>
                            <log-role-scope :role="owns(tab.id) ? 'owner' : undefined">
                                <slot :name="tab.id" :position="positions[tab.id]!" />
                            </log-role-scope>
                        </template>
                    </service-tabs>
                </section>

                <detail-side v-if="showDetail" :label="showEntry ? (entryKey ?? 'Entry') : idleLabel" :entry-key="showEntry ? entryKey : undefined"
                    :back-label="single ? activeLabel : undefined" :log-role="detailRole" @back="back">
                    <slot v-if="showEntry" name="entry" />
                    <slot v-else-if="tabSide" name="idle" />
                    <slot v-else name="overview" />
                </detail-side>
            </div>
        </template>
    </div>
</template>
