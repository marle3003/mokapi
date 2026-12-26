<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue'
import { exampleQueries, isSearchable } from '@/composables/search'
import { listKeyAction, stepIndex } from '@/composables/list-keys'
import type { SearchView } from '@/composables/use-search'
import { useTabs } from '@/composables/use-tabs'
import { metaLine } from '@/composables/search-row'
import SearchTips from '../SearchTips.vue'

// The left side of the search: the input, the chips, the select for the protocol and below them the results in groups, or
// what the search has to say instead (nothing typed, searching, nothing found, a text that can't be read, a failure).
// New recorded events are announced between the chips and the list, which doesn't move by itself.
// The state is `search` (see `useSearch`), this component shows it and handles the keys of the list.
const props = defineProps<{ search: SearchView }>()
const {
    inputText, state, chips, protocols, sections, address, selectedKey, loadingMore, loadMoreFailure, scrollTop, newResultsText,
} = props.search

const input = useTemplateRef<HTMLInputElement>('input')
const scroller = useTemplateRef<HTMLElement>('scroller')
const showTips = ref(false)
// a text that can't be read shows the tips, what is wrong is in them
const tipsOpen = computed(() => showTips.value || state.value.kind === 'invalid')
const hasResults = computed(() => state.value.kind === 'results' || state.value.kind === 'filtered')
// the notice belongs to the results of a text that is searched, not to the start, an invalid text or a failure
const notice = computed(() => ['results', 'none', 'filtered'].includes(state.value.kind) ? newResultsText.value : undefined)
const dimmed = computed(() => state.value.kind === 'results' && state.value.dimmed)

// The input has the focus when the view opens and when the Search icon or `/` ask for it, whether the view is open already or not
const { searchFocus } = useTabs()
const focusInput = () => input.value?.focus()
onMounted(() => {
    focusInput()
    scrollToRemembered()
    revealSelected()
})
watch(searchFocus, () => nextTick(focusInput))

// where the list was left: a tab that is shown again, or a list that was hidden behind a result
function scrollToRemembered() {
    if (scroller.value && scroller.value.scrollTop !== scrollTop.value) {
        scroller.value.scrollTop = scrollTop.value
    }
}
watch(scrollTop, scrollToRemembered, { flush: 'post' })

const itemLinks = () => [...scroller.value?.querySelectorAll<HTMLAnchorElement>('a.search-item') ?? []]
const linkOf = (key: string) => itemLinks().find(link => link.closest('li')?.dataset.searchKey === key)

function revealSelected() {
    const link = selectedKey.value === undefined ? undefined : linkOf(selectedKey.value)
    link?.scrollIntoView?.({ block: 'nearest' })
}

// Another result is selected by a click, the arrow keys or Next: it is in view, and the focus follows if the keys led there
watch(selectedKey, async () => {
    await nextTick()
    const link = selectedKey.value === undefined ? undefined : linkOf(selectedKey.value)
    if (link && scroller.value?.contains(document.activeElement)) {
        link.focus({ preventScroll: true })
    }
    revealSelected()
})

// A selected result that isn't in the list (a link, or the list after **Show**) has no neighbours, the arrow keys then move the focus in the list.
const selectedInList = computed(() => selectedKey.value !== undefined && props.search.keys.value.includes(selectedKey.value))

// The Tab key stops at the selected result, or at the first one, and the arrow keys move from there.
const tabStop = computed(() => selectedInList.value ? selectedKey.value : props.search.keys.value[0])

// The focus goes to the first result, or to the input if there is none. It stays where the user has put it in the meantime.
async function showNewResults() {
    const clicked = document.activeElement
    await props.search.retry()
    await nextTick()
    const active = document.activeElement
    if (active === clicked || active === document.body || active === null) {
        const first = itemLinks()[0]
        ;(first ?? input.value)?.focus()
    }
}

function onInputKeydown(event: KeyboardEvent) {
    if (event.isComposing) {
        return
    }
    if (event.key === 'Enter') {
        void props.search.searchNow()
    } else if (event.key === 'Escape') {
        event.preventDefault()
        // the first Escape clears the text, the next one closes the result
        void (inputText.value ? props.search.clearText() : props.search.select(undefined))
    } else if (event.key === 'ArrowDown' && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey) {
        const links = itemLinks()
        if (links.length > 0) {
            event.preventDefault()
            ;(links.find(l => l.tabIndex === 0) ?? links[0])!.focus()
        }
    }
}

// With a selected result the arrow keys select the neighbour (see `useSearch`), the list only moves the focus where none is
// selected, or the selected one isn't in the list. Up from the first result leads back to the input.
function onListKeydown(event: KeyboardEvent) {
    const action = listKeyAction(event)
    const link = (event.target as Element).closest<HTMLAnchorElement>('a.search-item')
    if (!link || (action !== 'previous' && action !== 'next')) {
        return
    }
    const links = itemLinks()
    const index = links.indexOf(link)
    if (action === 'previous' && index === 0) {
        event.preventDefault()
        focusInput()
    } else if (!selectedInList.value) {
        event.preventDefault()
        links[stepIndex(links.length, index, action)]?.focus()
    }
}

function clearFilter() {
    void props.search.clearFilter()
}

function onProtocolChange(event: Event) {
    void props.search.setProtocol((event.target as HTMLSelectElement).value)
}
</script>

<template>
    <div class="search-list" :class="{ 'is-dimmed': dimmed }">
        <div class="search-field">
            <input ref="input" v-model="inputText" type="text" aria-label="Search" placeholder="Path, topic, payload, file..."
                autocomplete="off" spellcheck="false" @keydown="onInputKeydown" />
            <button v-if="inputText" type="button" class="search-clear" aria-label="Clear search" title="Clear search" @click="search.clearText()">
                <i class="bi bi-x-lg" aria-hidden="true"></i>
            </button>
            <button v-if="isSearchable(inputText)" type="button" class="search-again" aria-label="Search again" title="Search again" @click="search.searchNow()">
                <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>
            </button>
        </div>

        <div v-if="hasResults" class="search-filters">
            <div class="search-chips" role="group" aria-label="What to show">
                <button v-for="chip in chips" :key="chip.id" type="button" class="filter-toggle" :aria-pressed="chip.selected"
                    :disabled="chip.disabled" @click="search.setGroup(chip.id)">
                    {{ chip.label }} <b v-if="chip.count !== undefined">{{ chip.count }}</b>
                </button>
            </div>
            <select v-if="protocols.length > 0" class="form-select form-select-sm search-protocol" aria-label="Protocol"
                :value="address.protocol" @change="onProtocolChange">
                <option value="">Protocol</option>
                <option v-for="protocol in protocols" :key="protocol.value" :value="protocol.value">{{ protocol.label }} ({{ protocol.count }})</option>
            </select>
        </div>

        <!-- The live region exists before the number appears, so screen readers announce it. Show is not part of it. -->
        <div class="search-notice" :class="{ 'is-shown': notice }">
            <span role="status">{{ notice }}</span>
            <button v-if="notice" type="button" class="search-link" aria-label="Show new results" @click="showNewResults">Show</button>
        </div>

        <div ref="scroller" class="search-scroll" @scroll="search.rememberScroll(scroller!.scrollTop)" @keydown="onListKeydown">
            <template v-if="state.kind === 'start'">
                <p class="search-intro">Finds what you defined, what Mokapi recorded and your files.</p>
                <ul class="search-examples" aria-label="Example queries">
                    <li v-for="example in exampleQueries" :key="example.query">
                        <button type="button" class="search-example" @click="search.searchFor(example.query)">
                            <code>{{ example.query }}</code>
                            <span>{{ example.hint }}</span>
                        </button>
                    </li>
                </ul>
            </template>

            <div v-else-if="state.kind === 'invalid'" class="search-warning" role="alert">
                <b>{{ state.title }}</b>
                <template v-if="state.hint">{{ state.hint }}</template>
            </div>

            <div v-else-if="state.kind === 'failed'" class="search-warning" role="alert">
                <b>Search failed</b>
                {{ state.reason }}
                <button type="button" class="search-link" @click="search.retry()">Try again</button>
            </div>

            <p v-else-if="state.kind === 'searching'" class="search-note" role="status">Searching...</p>

            <div v-else-if="state.kind === 'none'" class="search-state" role="status">
                <h3>{{ state.title }}</h3>
                <p v-if="state.suggestion">Try <code>{{ state.suggestion }}</code> to find words that start with it.</p>
                <p>{{ state.note }}</p>
            </div>

            <div v-else-if="state.kind === 'filtered'" class="search-state" role="status">
                <h3>{{ state.title }}</h3>
                <button type="button" class="btn btn-outline-secondary btn-compact" @click="clearFilter">Clear filter</button>
            </div>

            <template v-else>
                <p v-if="state.busy" class="search-note" role="status">Searching...</p>
                <section v-for="section in sections" :key="section.group" class="search-group" :aria-label="section.label">
                    <h3 v-if="!address.group" class="search-group-head">
                        {{ section.label }}
                        <button v-if="section.showAll" type="button" class="search-link" :aria-label="`Show all ${section.total} ${section.label.toLowerCase()} results`"
                            @click="search.setGroup(section.group)">Show all {{ section.total }}</button>
                    </h3>
                    <ul class="search-items">
                        <li v-for="row in section.rows" :key="row.key" :data-search-key="row.key">
                            <router-link custom :to="search.selectionLocation(row.key)" v-slot="{ href }">
                                <a class="search-item" :href="href" :aria-current="row.key === selectedKey ? 'true' : undefined"
                                    :tabindex="row.key === tabStop ? 0 : -1" @click="search.onRowClick($event, row.key)">
                                    <span class="search-item-head">
                                        <span class="badge" :class="row.method ? ['operation', row.method.toLowerCase()] : 'bg-secondary'">{{ row.badge }}</span>
                                        <span class="search-item-title" :title="row.tooltip">{{ row.title }}</span>
                                        <span v-if="row.status" class="search-item-status" :class="row.status.tone">{{ row.status.text }}</span>
                                    </span>
                                    <span v-if="row.reason" class="search-item-sub search-item-reason" :class="row.reason.tone" :title="row.reason.text">{{ row.reason.text }}</span>
                                    <span v-else-if="metaLine(row) || row.matches.length" class="search-item-sub">
                                        {{ metaLine(row) }}<template v-if="metaLine(row) && row.matches.length"> · </template><template v-for="(part, i) in row.matches" :key="i"><mark v-if="part.marked">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template>
                                    </span>
                                </a>
                            </router-link>
                        </li>
                    </ul>
                    <div v-if="section.hasMore" class="search-more">
                        <span>{{ section.items.length }} of {{ section.total }}</span>
                        <span v-if="loadMoreFailure" class="search-more-failed" role="alert">{{ loadMoreFailure }}</span>
                        <button type="button" class="search-link" :disabled="loadingMore" @click="search.loadMore()">
                            {{ loadMoreFailure ? 'Try again' : 'Load more' }}
                        </button>
                    </div>
                </section>
            </template>

            <div v-if="state.kind !== 'invalid'" class="search-tips-toggle">
                <button type="button" class="search-link" :aria-expanded="tipsOpen" @click="showTips = !showTips">
                    {{ tipsOpen ? 'Hide search tips' : 'Search tips' }}
                </button>
            </div>
            <search-tips v-if="tipsOpen" />
        </div>
    </div>
</template>
