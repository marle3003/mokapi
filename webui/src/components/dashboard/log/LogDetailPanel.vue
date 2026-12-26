<script setup lang="ts">
import { computed } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { sitePath } from '@/composables/site-base'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import Loading from '@/components/Loading.vue'
import type { ServiceLoadState } from '@/composables/service'
import type { Neighbour, Neighbours } from '@/composables/log-selection'

// The shell of the detail panel beside a log: the protocol puts its content into the slot.
const props = defineProps<{
    // the accessible name of the panel, e.g. "Request details"
    label: string
    // the full view of the selected row, left out for a row that has none
    fullView?: RouteLocationRaw
    // what the load of the selected row's event came to, `useRequestEvent` returns it
    state: ServiceLoadState
    // what the event is, e.g. "HTTP request": it names the subject in "could not be loaded" and "not found"
    subject: string
    // a failed load still has the event of an earlier load in the slot, the notice then sits above it.
    // Without data `fullView` is hidden, it would fail too.
    hasData?: boolean
    // whether there is a newer and an older row, a log without them has no buttons for it
    neighbours?: Neighbours
    // where the panel covers its log or came from: the text of the button that leads back to it
    back?: string
    // the log is beside the panel unless there is little room: the button back is shown only then
    backNarrowOnly?: boolean
}>()
const emit = defineEmits<{ close: [], neighbour: [direction: Neighbour], retry: [] }>()

const canOpenFullView = computed(() => props.state.status !== 'notFound' && !(props.state.status === 'failed' && !props.hasData))

const stepButtons: { direction: Neighbour, text: string, title: string }[] = [
    { direction: 'newer', text: 'Newer', title: 'Newer (arrow up)' },
    { direction: 'older', text: 'Older', title: 'Older (arrow down)' },
]
</script>

<template>
    <section class="log-detail-panel" :aria-label="label">
        <div class="log-detail-actions">
            <button v-if="back" type="button" class="btn btn-outline-secondary btn-compact log-detail-back" :class="{ 'narrow-only': backNarrowOnly }"
                @click="$emit('close')">
                <i class="bi bi-arrow-left" aria-hidden="true"></i> {{ back }}
            </button>
            <template v-if="neighbours && state.status !== 'notFound'">
                <!-- not `disabled`: the button keeps the keyboard focus at the end of the list -->
                <button v-for="step in stepButtons" :key="step.direction" type="button" class="btn btn-outline-secondary btn-compact"
                    :class="{ disabled: !neighbours[step.direction] }" :aria-disabled="neighbours[step.direction] ? undefined : 'true'"
                    :title="step.title" @click="neighbours[step.direction] && emit('neighbour', step.direction)">
                    {{ step.text }}
                </button>
            </template>
            <router-link v-if="fullView && canOpenFullView" :to="fullView">Full details</router-link>
            <button type="button" class="btn-close" aria-label="Close" @click="$emit('close')"></button>
        </div>
        <div v-if="state.status === 'notFound'" class="log-detail-not-found">
            <h2>{{ subject }} not found</h2>
            <p>
                Mokapi keeps only the latest events and loses them when it restarts.
                <a :href="sitePath('/docs/configuration/static/cli-flags#event-store-default-size')">Event store size</a>
            </p>
        </div>
        <template v-else>
            <service-load-notice v-if="state.status === 'failed'" class="log-detail-notice" :state="state" :subject="subject"
                :has-service="hasData" @retry="emit('retry')" />
            <slot />
            <loading v-if="state.status === 'loading'" />
        </template>
    </section>
</template>
