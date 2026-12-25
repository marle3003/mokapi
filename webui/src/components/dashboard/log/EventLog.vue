<script setup lang="ts">
import { computed, reactive, useId, useTemplateRef, type Ref } from 'vue'
import type { LogState } from '@/composables/use-filtered-log'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import DockedPanel from '../DockedPanel.vue'
import Paging from '../Paging.vue'
import LogPauseButton from './LogPauseButton.vue'
import StateMessage from '../StateMessage.vue'

// The frame of a log: toolbar, the list with the table or why there is none, paging and the detail panel.
// The panel is shown at the right edge of the dashboard view (see TabbedLayout), without that place beside the list.
// The log brings its filters, table, panel and the text of its empty state as slots.
const props = defineProps<{
    // what the composable of the log returns, see `useFilteredLog` and `useLogSelection`
    log: {
        state: Ref<LogState>
        loadFailure: Ref<string | null>
        retry: () => void
        // only counted for a log with "Only failed"
        failedCount: Ref<number | undefined>
        paging: { current: number, size: number }
        result: Ref<ServiceEventPage | null>
        events: Ref<ServiceEvent[]>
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
    noun: 'request' | 'stream' | 'call' | 'message' | 'mail' | 'run' | 'event'
    // the heading and accessible name of the log, e.g. "Recent Requests"
    title: string
    // shows the heading, where two logs share a view
    heading?: boolean
}>()

defineSlots<{
    // below a visible heading: what the log shows
    description?: () => unknown
    // the chips and "Add filter" of the toolbar
    filters?: () => unknown
    // below "No ... yet": what fills the log
    empty: () => unknown
    // the table of the rows, named by the heading of the log
    table: (props: { headingId: string }) => unknown
    // the detail panel while a row is selected
    panel: () => unknown
}>()

// unwraps the refs of the composable
const log = reactive(props.log)
const plural = computed(() => `${props.noun}s`)
const capitalizedPlural = computed(() => plural.value.charAt(0).toUpperCase() + plural.value.slice(1))
// a view can have two logs
const headingId = useId()

useCoveringPanel(useTemplateRef<HTMLElement>('root'), computed(() => log.selectedId))
</script>

<template>
    <div ref="root" class="event-log" :class="{ 'has-panel': log.selectedId }">
        <template v-if="heading">
            <h2 :id="headingId" class="log-heading">{{ title }}</h2>
            <p v-if="$slots.description" class="log-description"><slot name="description" /></p>
        </template>

        <div class="log-toolbar">
            <button v-if="log.filter" type="button" class="only-failed" :aria-pressed="log.filter.failed"
                @click="log.filter.failed = !log.filter.failed">
                Only failed
                <b v-if="log.failedCount !== undefined" :class="{ 'has-failed': log.failedCount > 0 }">{{ log.failedCount }}</b>
            </button>
            <slot name="filters" />
            <log-pause-button v-if="log.canPause" :paused="log.paused" @toggle="log.togglePause" />
        </div>

        <div class="log-layout" :class="{ 'has-panel': log.selectedId }">
            <section class="log-list" :aria-labelledby="headingId">
                <h2 v-if="!heading" :id="headingId" class="visually-hidden">{{ title }}</h2>

                <p v-if="log.state === 'loading'" class="log-loading" role="status">Loading {{ plural }}...</p>
                <state-message v-else-if="log.state === 'failed'" :title="`${capitalizedPlural} could not be loaded`" role="alert">
                    <p>{{ log.loadFailure }}</p>
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.retry">Try again</button>
                </state-message>
                <state-message v-else-if="log.state === 'empty'" :title="`No ${plural} yet`">
                    <slot name="empty" />
                </state-message>
                <state-message v-else-if="log.state === 'nothing-failed'" title="Nothing failed">
                    <button type="button" class="btn btn-outline-secondary btn-compact" @click="log.filter!.failed = false">Show all {{ plural }}</button>
                </state-message>
                <state-message v-else-if="log.state === 'no-match'" :title="`No ${noun} matches the filter`">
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

            <docked-panel>
                <slot name="panel" />
            </docked-panel>
        </div>
    </div>
</template>
