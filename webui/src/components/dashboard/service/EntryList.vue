<script setup lang="ts">
import { computed, onMounted, useTemplateRef, watch } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { nameSegments, revealOffset, type EntryKind, type EntryListState, type ListEntry } from '@/composables/entry-list'
import { stayInTab } from '@/composables/dashboard-tabs'
import { listKeyAction, stepIndex } from '@/composables/list-keys'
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

function entryLinks(): HTMLElement[] {
    return [...scroller.value?.querySelectorAll<HTMLElement>('a.entry-link') ?? []]
}

function onKeydown(event: KeyboardEvent) {
    const action = listKeyAction(event)
    const link = (event.target as Element).closest<HTMLElement>('a.entry-link')
    if (!action || !link) {
        return
    }
    event.preventDefault()
    if (action === 'open') {
        link.click()
        return
    }
    const links = entryLinks()
    links[stepIndex(links.length, links.indexOf(link), action)]?.focus()
}

// A list that goes away loses its focus without a target. Only a move to something else is forgotten.
function onFocusout(event: FocusEvent) {
    const target = event.relatedTarget as Node | null
    if (target && !scroller.value?.contains(target)) {
        focused.value = undefined
    }
}

function focus() {
    (entryLinks().find(l => l.tabIndex === 0) ?? entryLinks()[0])?.focus()
}

// By tag the entry can be in several groups: one of them in view is enough, otherwise a click in a
// lower group would scroll up to the first one.
function revealCurrent() {
    const view = scroller.value
    if (!view) {
        return
    }
    const area = view.getBoundingClientRect()
    const offsets = [...view.querySelectorAll('[aria-current]')].map(item => revealOffset(item.getBoundingClientRect(), area))
    if (offsets.length > 0 && !offsets.includes(0)) {
        view.scrollTop += offsets[0]!
    }
}

onMounted(() => {
    if (!scroller.value) {
        return
    }
    if (scrollTop.value === undefined) {
        revealCurrent()
    } else {
        scroller.value.scrollTop = scrollTop.value
    }
    entryLinks().find(l => l.dataset.entry === focused.value)?.focus({ preventScroll: true })
})

// another entry (Back, a link elsewhere) can be out of view
watch(() => props.current, revealCurrent, { flush: 'post' })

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

            <div v-else ref="scroller" class="entry-scroll" @scroll="scrollTop = scroller!.scrollTop" @keydown="onKeydown" @focusout="onFocusout">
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

<style scoped>
.entry-list {
    display: flex;
    flex-direction: column;
    min-height: 0;
}
.entry-toolbar {
    flex: none;
    margin-bottom: .5rem;
}
.entry-scroll {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
}
.entry-rows {
    margin: 0;
    padding: 0;
    list-style: none;
}
/* small and muted: the entries are the content, the group only sorts them */
.entry-group {
    margin: 0;
    padding: .75rem .5rem .25rem;
    font-size: .75rem;
    font-weight: 400;
    color: var(--layout-text-muted);
}
.entry-group:first-child {
    padding-top: .25rem;
}
.entry {
    border-radius: 4px;
}
.entry:hover {
    background-color: var(--layout-hover-background);
}
/* no bold: it would break long names at other places */
.entry.current,
.entry.current:hover {
    background-color: var(--layout-selected-background);
}
.entry:has(.entry-link:focus-visible) {
    outline: 2px solid var(--layout-accent);
    outline-offset: -2px;
}
.entry-link {
    display: flex;
    align-items: baseline;
    gap: .5rem;
    padding: .375rem .5rem;
    color: var(--layout-text);
    text-decoration: none;
    font-size: .9rem;
}
.entry-link:focus-visible {
    outline: 0;
}
.entry-name {
    flex: 1 1 0;
    min-width: 0;
    line-height: 1.4;
    overflow-wrap: break-word;
}
.entry-name.deprecated {
    text-decoration: line-through;
    color: var(--layout-text-muted);
}
.entry-failed,
.entry-count {
    flex: none;
    font-size: .75rem;
    font-variant-numeric: tabular-nums;
    color: var(--layout-text-subtle);
}
.entry-failed {
    color: var(--layout-status-error);
    font-weight: 600;
}
.entry.current .entry-count {
    color: var(--layout-text-muted);
}
</style>
