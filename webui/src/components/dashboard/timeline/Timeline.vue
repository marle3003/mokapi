<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { formatTime, timelineProtocols } from '@/composables/timeline'
import { fullViewLocation, useTimeline } from '@/composables/use-timeline'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import Loading from '@/components/Loading.vue'
import DockedPanel from '../DockedPanel.vue'
import Paging from '../Paging.vue'
import ScriptName from '../ScriptName.vue'
import LogPauseButton from '../log/LogPauseButton.vue'
import TimelineDetailPanel from './TimelineDetailPanel.vue'

const table = useTemplateRef<HTMLElement>('table')
const {
    filter, protocolsOpen, toggleProtocol, paging, isLoading, paused, canPause, togglePause,
    chains, pageOfRoots, rows, chainSize, scriptOf, selectedEvent, selectedId, select, onRowClick, onLinkClick,
} = useTimeline(table)

useCoveringPanel(useTemplateRef<HTMLElement>('root'), selectedId)

const toneClass = { success: 'text-bg-success', warning: 'text-bg-warning', error: 'text-bg-danger' }

// The protocols menu closes when the focus leaves it.
function onMenuFocusOut(e: FocusEvent) {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) {
        protocolsOpen.value = false
    }
}
</script>

<template>
    <div ref="root" class="log-layout" :class="{ 'has-panel': selectedId }">
        <section class="card" aria-labelledby="timeline-title">
            <div class="card-body">
                <h2 id="timeline-title" class="card-title text-center">Timeline</h2>
                <div class="log-toolbar">
                    <div class="dropdown" @focusout="onMenuFocusOut">
                        <button type="button" class="btn btn-outline-secondary btn-compact dropdown-toggle"
                            aria-haspopup="true" :aria-expanded="protocolsOpen" @click="protocolsOpen = !protocolsOpen">
                            Protocols<span v-if="filter.protocols.length > 0"> ({{ filter.protocols.length }})</span>
                        </button>
                        <div class="dropdown-menu" :class="{ show: protocolsOpen }" role="group" aria-label="Protocols">
                            <label v-for="protocol in timelineProtocols" :key="protocol.id" class="dropdown-item">
                                <input type="checkbox" class="form-check-input me-2"
                                    :checked="filter.protocols.includes(protocol.id)" @change="toggleProtocol(protocol.id)" />
                                {{ protocol.label }}
                            </label>
                        </div>
                    </div>
                    <div class="form-check form-switch mb-0">
                        <input id="timeline-only-chains" v-model="filter.onlyChains" type="checkbox" class="form-check-input" role="switch" />
                        <label for="timeline-only-chains" class="form-check-label">Only chains</label>
                    </div>
                    <log-pause-button v-if="canPause" :paused="paused" @toggle="togglePause" />
                </div>

                <div class="table-responsive">
                    <table ref="table" class="table dataTable selectable" aria-label="Timeline">
                        <thead>
                            <tr>
                                <th scope="col" class="text-left col-2">Time</th>
                                <th scope="col" class="text-left col-1">Protocol</th>
                                <th scope="col" class="text-left col">Event</th>
                                <th scope="col" class="text-center col-1">Status</th>
                                <th scope="col" class="text-left col-2">Source</th>
                                <th scope="col" class="text-center col-1">Chain</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="row in rows" :key="row.event.id" :data-depth="row.depth" :data-event-id="row.event.id"
                                :aria-selected="row.event.id === selectedId ? 'true' : undefined"
                                @click="onRowClick($event, row.event.id)">
                                <td>{{ row.depth === 0 ? formatTime(row.event.time) : row.offset }}</td>
                                <td><span class="badge bg-secondary">{{ row.label }}</span></td>
                                <td>
                                    <div :style="{ paddingLeft: `${row.depth * 1.25}rem` }">
                                        <div class="d-flex align-items-baseline">
                                            <i v-if="row.depth > 0" class="bi bi-arrow-return-right me-1" aria-hidden="true"></i>
                                            <router-link v-if="fullViewLocation(row.event)" custom :to="fullViewLocation(row.event)!" v-slot="{ href }">
                                                <a class="row-link" :href="href" @click="onLinkClick">{{ row.title }}</a>
                                            </router-link>
                                            <span v-else>{{ row.title }}</span>
                                        </div>
                                        <div v-if="row.missingCause" class="small text-muted">caused by an event that is no longer kept</div>
                                    </div>
                                </td>
                                <td class="text-center">
                                    <span v-if="row.status" class="badge" :class="toneClass[row.status.tone]">{{ row.status.text }}</span>
                                </td>
                                <td>
                                    <template v-if="row.depth === 0">{{ row.service }}</template>
                                    <script-name v-else-if="scriptOf(row)" :name="scriptOf(row)!" />
                                </td>
                                <td class="text-center">
                                    <template v-if="row.depth === 0 && chainSize.get(row.event.id)! > 1">
                                        {{ chainSize.get(row.event.id) }} events
                                    </template>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <loading v-if="isLoading && rows.length === 0" />
                <p v-else-if="rows.length === 0" class="text-center text-muted">No events</p>
                <Paging v-if="chains.length > 0"
                    item-label="root events"
                    :count="pageOfRoots.length"
                    :total="chains.length"
                    v-model:current="paging.current"
                    v-model:size="paging.size"
                />
            </div>
        </section>

        <docked-panel>
            <timeline-detail-panel v-if="selectedId" :event="selectedEvent" back="Timeline" @close="select(undefined)" />
        </docked-panel>
    </div>
</template>
