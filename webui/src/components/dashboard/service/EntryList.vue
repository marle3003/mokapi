<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { nameSegments, type EntryKind, type EntryListState, type ListEntry } from '@/composables/entry-list'
import { stayInTab } from '@/composables/dashboard-tabs'
import { useEntryFocus } from '@/composables/use-entry-focus'
import { useTabs } from '@/composables/use-tabs'
import StateMessage from '@/components/dashboard/StateMessage.vue'
import TableFilter from '@/components/dashboard/TableFilter.vue'
import TableNoMatch from '@/components/dashboard/TableNoMatch.vue'
import TagToolbar from '@/components/dashboard/TagToolbar.vue'

// The list of the paths, webhooks, topics, channels or mailboxes of a service, one line per entry. It
// shows the state of `list` and doesn't own any: the frame of the service keeps the list (so that the text
// filter stays when the user looks at another tab), and keeps the scroll position and the entry that has
// the focus through `v-model:scrollTop` and `v-model:focused`, because the list is mounted again.
const props = defineProps<{
    list: EntryListState
    kind: EntryKind
    // the name of the entry that the right side shows
    current?: string
    to: (entry: ListEntry) => RouteLocationRaw
}>()

// not scrolled yet: a list that opens on a selected entry scrolls to it
const scrollTop = defineModel<number>('scrollTop')
const focused = defineModel<string | undefined>('focused')

const labels: Record<EntryKind, { label: string, empty: string, noEntries: string }> = {
    paths: { label: 'Paths', empty: 'No paths', noEntries: 'The specification of this service defines no paths.' },
    webhooks: { label: 'Webhooks', empty: 'No webhooks', noEntries: 'The specification of this service defines no webhooks.' },
    topics: { label: 'Topics', empty: 'No topics', noEntries: 'The specification of this service defines no topics.' },
    channels: { label: 'Channels', empty: 'No channels', noEntries: 'The specification of this service defines no channels.' },
    mailboxes: { label: 'Mailboxes', empty: 'No mailboxes', noEntries: 'This service defines no mailboxes.' },
}
const text = computed(() => labels[props.kind])

// a click browses the entries in its dashboard tab, also if another tab shows the entry
const { activeId } = useTabs()
const target = (entry: ListEntry) => stayInTab(props.to(entry), activeId.value)

const isEmpty = computed(() => props.list.groups.value.length === 0 && !props.list.filter.noMatch.value && !props.list.noTagMatch.value)

// The Tab key stops at the selected entry, or at the first one, and the arrow keys move from there.
const tabStop = computed(() => {
    const groups = props.list.groups.value
    const selected = groups.findIndex(g => g.rows.some(e => e.name === props.current))
    return selected >= 0 ? `${selected}/${props.current}` : groups[0] ? `0/${groups[0].rows[0]?.name}` : undefined
})

// The refs of `list` belong to the frame, which is why the list writes into them: the prop is the state,
// not a value that the list may only read.
const owned = () => props.list
const tags = computed({ get: () => owned().tags.value, set: value => { owned().tags.value = value } })
const grouping = computed({ get: () => owned().grouping.value, set: value => { owned().grouping.value = value } })
const filterText = computed({ get: () => owned().filter.text.value, set: value => { owned().filter.text.value = value } })

const scroller = useTemplateRef<HTMLElement>('scroller')

const { onScroll, onKeydown, onFocusout, focus, revealCurrent } = useEntryFocus(scroller, scrollTop, focused, () => props.current)

defineExpose({ focus, revealCurrent })
</script>

<template>
    <section class="entry-list" :aria-label="text.label">
        <state-message v-if="isEmpty" :title="text.empty">
            <p>{{ text.noEntries }}</p>
        </state-message>

        <template v-else>
            <tag-toolbar v-model:selected="tags" v-model:grouping="grouping" :tags="list.allTags.value" :noun="kind" menu
                class="entry-toolbar">
                <template #filter>
                    <table-filter v-model="filterText" :noun="kind" />
                </template>
            </tag-toolbar>

            <state-message v-if="list.noTagMatch.value" title="No match for the selected tags">
                <button type="button" class="btn btn-outline-secondary btn-compact" @click="list.clearTags()">Clear filter</button>
            </state-message>
            <table-no-match v-else-if="list.filter.noMatch.value" :text="list.filter.term.value" @clear="list.filter.clear()" />

            <div v-else ref="scroller" class="entry-scroll" @scroll="onScroll" @keydown="onKeydown" @focusout="onFocusout">
                <template v-for="(group, groupIndex) in list.groups.value" :key="group.heading ?? ''">
                    <h3 v-if="group.heading" class="entry-group" :title="group.description">{{ group.heading }}</h3>
                    <ul :aria-label="group.heading ?? text.label" class="entry-rows">
                        <li v-for="entry in group.rows" :key="entry.name" class="entry" :class="{ current: entry.name === current }"
                            :title="entry.summary || undefined">
                            <router-link class="entry-link" :to="target(entry)" :data-entry="entry.name"
                                :aria-current="entry.name === current ? 'page' : undefined"
                                :tabindex="tabStop === `${groupIndex}/${entry.name}` ? 0 : -1"
                                @focus="focused = entry.name">
                                <span class="entry-name" :class="{ deprecated: entry.deprecated }">
                                    <template v-for="(segment, i) in nameSegments(entry.name)" :key="i">
                                        <span v-if="segment.param" class="param">{{ segment.text }}</span>
                                        <template v-else>{{ segment.text }}</template>
                                        <wbr v-if="i < nameSegments(entry.name).length - 1">
                                    </template>
                                    <span v-if="entry.deprecated" class="visually-hidden"> deprecated</span>
                                </span>
                                {{ ' ' }}
                                <span v-if="entry.failed > 0" class="entry-failed">{{ entry.failed }} failed</span>
                                {{ ' ' }}
                                <span v-if="entry.count !== undefined" class="entry-count" :class="{ 'entry-count-zero': entry.count === 0 }">{{ entry.count }}</span>
                            </router-link>
                        </li>
                    </ul>
                </template>
            </div>
        </template>
    </section>
</template>
