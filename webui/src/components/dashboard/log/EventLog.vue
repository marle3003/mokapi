<script setup lang="ts">
import { computed, reactive, useId, useTemplateRef, type Ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import type { LogState } from '@/composables/use-filtered-log'
import { useLogRole } from '@/composables/log-role'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import DockedPanel from '../DockedPanel.vue'
import Paging from '../Paging.vue'
import LogPauseButton from './LogPauseButton.vue'
import StateMessage from '../StateMessage.vue'

// The frame of a log: toolbar, the list with the table or why there is none, paging and the detail panel.
// The panel is shown at the right edge of the dashboard view (see TabbedLayout), without that place beside the list.
// The log brings its filters, table, panel and the text of its empty state as slots.
//
// In the frame of a service (see `LogRole`) the log on the left shows the entry that it is filtered by as a chip, and its
// panel is in the right side, so the rows beside it keep their place. The frame covers the right side and restores it.
const props = defineProps<{
    // what the composable of the log returns, see `useFilteredLog` and `useLogSelection`
    log: {
        state: Ref<LogState>
        loadFailure: Ref<string | null>
        retry: () => void
        // only counted for a log with "Only failed"
        failedCount: Ref<number | undefined>
        paging: { current: number, size: number }
        // only the total is read, an entry can be an event or something that groups them (a chain of the Timeline)
        result: Ref<{ total: number } | null>
        events: Ref<unknown[]>
        paused: Ref<boolean>
        canPause: Ref<boolean>
        togglePause: () => void
        // the selected row, which the panel shows
        selectedId: Ref<string | undefined>
        // only a log that offers "Only failed" has a filter
        filter?: { failed: boolean }
        clearFilter?: () => void
    }
    // what an entry of the log is called in its texts
    noun: 'request' | 'stream' | 'call' | 'message' | 'mail' | 'run' | 'event' | 'chain'
    // the heading and accessible name of the log, e.g. "Recent Requests"
    title: string
    // shows the heading, where two logs share a view
    heading?: boolean
    // the entry that the log is filtered by, e.g. "Path: POST /pet": a chip that can only be removed
    entry?: string
    // where the log opens in a tab of its own, an icon beside Pause
    openAsTab?: RouteLocationRaw
    // what the log is called where the entries are not (`Timeline could not be loaded`), the capitalized plural of the noun otherwise
    subject?: string
    // the title of the empty log where it doesn't name the entries (`No events yet` for the chains of the Timeline)
    emptyTitle?: string
    // the title of a filter without a match where the noun doesn't say it (`Nothing matches the filter` of the jobs). Only failed
    // without a failure is such a filter then, and Clear filter switches it off.
    noMatchTitle?: string
}>()

defineEmits<{ removeEntry: [] }>()

defineSlots<{
    // below a visible heading: what the log shows
    description?: () => unknown
    // the chips and "Add filter" of the toolbar
    filters?: () => unknown
    // below "No ... yet": what fills the log
    empty: () => unknown
    // above the rows, e.g. why a reload failed
    notice?: () => unknown
    // the table of the rows, named by the heading of the log
    table: (props: { headingId: string }) => unknown
    // the detail panel while a row is selected
    // a log without it has no place for a panel beside its list
    panel?: () => unknown
}>()

// unwraps the refs of the composable
const log = reactive(props.log)
const plural = computed(() => `${props.noun}s`)
const failedSubject = computed(() => props.subject ?? plural.value.charAt(0).toUpperCase() + plural.value.slice(1))
// a view can have two logs
const headingId = useId()

// Only a log outside of the frame has its panel at the edge of the view. In the frame the panel of the log on the left is in the
// right side, which the frame covers and restores (`useCoveredDetail`), and a log that only opens has none.
const outsideOfFrame = useLogRole() === undefined
const hasPanel = computed(() => !!log.selectedId && outsideOfFrame)
if (outsideOfFrame) {
    useCoveringPanel(useTemplateRef<HTMLElement>('root'), computed(() => log.selectedId))
}
</script>

<template>
    <div ref="root" class="event-log" :class="{ 'has-panel': hasPanel }">
        <template v-if="heading">
            <h2 :id="headingId" class="log-heading">{{ title }}</h2>
            <p v-if="$slots.description" class="log-description"><slot name="description" /></p>
        </template>

        <div v-if="log.filter || $slots.filters || openAsTab || log.canPause" class="log-toolbar">
            <button v-if="log.filter" type="button" class="only-failed" :aria-pressed="log.filter.failed"
                @click="log.filter.failed = !log.filter.failed">
                Only failed
                <b v-if="log.failedCount !== undefined" :class="{ 'has-failed': log.failedCount > 0 }">{{ log.failedCount }}</b>
            </button>
            <slot name="filters" />
            <div v-if="openAsTab || log.canPause" class="log-actions">
                <router-link v-if="openAsTab" :to="openAsTab" class="btn btn-outline-secondary btn-compact log-open-tab" title="Open as tab" aria-label="Open as tab">
                    <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>
                </router-link>
                <log-pause-button v-if="log.canPause" :paused="log.paused" @toggle="log.togglePause" />
            </div>
        </div>

        <div v-if="entry" class="entry-chip">
            <span class="entry-chip-label" :title="entry">{{ entry }}</span>
            <button type="button" class="entry-chip-remove" :aria-label="`Remove ${entry}`" @click="$emit('removeEntry')">
                <i class="bi bi-x" aria-hidden="true"></i>
            </button>
        </div>

        <!-- above the rows and not in their scroll area, so it stays in view -->
        <div v-if="log.state === 'list' && $slots.notice" class="log-notice">
            <slot name="notice" />
        </div>

        <div class="log-layout" :class="{ 'has-panel': hasPanel }">
            <section class="log-list" :aria-labelledby="headingId">
                <h2 v-if="!heading" :id="headingId" class="visually-hidden">{{ title }}</h2>

                <p v-if="log.state === 'loading'" class="log-loading" role="status">Loading {{ plural }}...</p>
                <state-message v-else-if="log.state === 'failed'" :title="`${failedSubject} could not be loaded`" role="alert">
                    <p>{{ log.loadFailure }}</p>
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.retry">Try again</button>
                </state-message>
                <state-message v-else-if="log.state === 'empty'" :title="emptyTitle ?? `No ${plural} yet`">
                    <slot name="empty" />
                </state-message>
                <state-message v-else-if="log.state === 'nothing-failed' && noMatchTitle" :title="noMatchTitle">
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.filter!.failed = false">Clear filter</button>
                </state-message>
                <state-message v-else-if="log.state === 'nothing-failed'" title="Nothing failed">
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.filter!.failed = false">Show all {{ plural }}</button>
                </state-message>
                <state-message v-else-if="log.state === 'no-match'" :title="noMatchTitle ?? `No ${noun} matches the filter`">
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.clearFilter?.()">Clear filter</button>
                </state-message>

                <template v-else>
                    <slot name="table" :heading-id="headingId" />

                    <Paging v-if="log.result"
                        :item-label="plural"
                        :count="log.events.length"
                        :total="log.result.total"
                        v-model:current="log.paging.current"
                        v-model:size="log.paging.size"
                    />
                </template>
            </section>

            <!-- the place of the panel in the right side is there only while the panel is open -->
            <docked-panel v-if="log.selectedId && $slots.panel">
                <slot name="panel" />
            </docked-panel>
        </div>
    </div>
</template>
