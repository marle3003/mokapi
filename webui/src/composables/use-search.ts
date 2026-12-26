import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { refreshIntervalSeconds } from '@/composables/auto-refresh'
import { useConnection } from '@/composables/connection'
import { stayInTab } from '@/composables/dashboard-tabs'
import { adjacentId, isPlainClick, logKeyAction } from '@/composables/log-selection'
import { transformPath } from '@/composables/site-base'
import { useRefreshManager } from '@/composables/refresh-manager'
import { useTabs } from '@/composables/use-tabs'
import {
    addressOf, allPerGroup, appendPage, chipsOf, debounceMs, isSearchable, pageSize, protocolOptions, queryOf, queryProblem, resultsFrom,
    resultsKey, searchGroups, searchPath, searchState, sectionsOf, SearchFailure,
    type GroupChoice, type SearchAddress, type SearchAnswer, type SearchResults,
} from './search'
import { parseSearchKey, searchKey } from './search-key'
import { countNewResults, newResultsLimit, newResultsText } from './search-new-results'
import { recallSearch, rememberScroll, rememberSearch } from './search-memory'
import { searchRow } from './search-row'

// every view has its own task in the refresh manager
let views = 0

type Page = Parameters<typeof searchPath>[1]

async function fetchAnswer(address: SearchAddress, page: Page, fetch: ReturnType<typeof useConnection>['monitoredFetch']): Promise<SearchAnswer> {
    const res = await fetch(transformPath(searchPath(address, page)))
    // a failure of a proxy in front of Mokapi is no JSON
    const body = await res.json().catch(() => undefined)
    if (!res.ok) {
        throw new SearchFailure(body?.message ?? `${res.status} ${res.statusText}`, res.status)
    }
    return body
}

const failureOf = (e: unknown) => e instanceof SearchFailure ? e : new SearchFailure((e as Error).message)

// What the components of the view share: the left side and the right side are given it as one.
export type SearchView = ReturnType<typeof useSearch>

// The state of the search view: text, filters and selection are in the address (so a link, a pinned tab and Back
// restore them), the results are loaded for it and kept per tab (see search-memory.ts).
//
// - The input holds the text. 1 s after the last key, or at once with `searchNow`, it goes into the address (a step in the
//   history, like a filter). A text that can't be read goes nowhere, the state says what is wrong.
// - All asks for each group in a request of its own, a chip for its group. An answer that a newer search has overtaken is dropped.
// - With auto refresh (`?refresh=`) a check asks for the recorded events of the search and counts those that are new, the list
//   doesn't change. **Show** and `searchNow` load the first page again.
// - The selection replaces the history step. **Previous** and **Next** and the arrow keys follow the list as it is shown. A new
//   text leaves it, a chip or a protocol doesn't.
export function useSearch() {
    const route = useRoute()
    const router = useRouter()
    const tabs = useTabs()
    const { isConnected, monitoredFetch } = useConnection()
    const refreshManager = useRefreshManager()

    const address = computed(() => addressOf(route.query))
    const inputText = ref(address.value.text)
    // the text that the address has, or soon will: tells a change by the user from one that comes through the address (Back)
    let committed = address.value.text
    let debounce: ReturnType<typeof setTimeout> | undefined

    const results = shallowRef<SearchResults>()
    const loading = ref(false)
    const loadingMore = ref(false)
    const failure = shallowRef<SearchFailure>()
    const loadMoreFailure = ref<string>()
    // where the list was left, for the view to scroll to when it shows the remembered results
    const scrollTop = ref(0)
    // Every search and every change of the address counts up: what comes back for an older number is dropped.
    let latest = 0
    // how many recorded events arrived since the results were loaded, found by the last check
    const newCount = ref(0)
    // the search that a check is running for, so a slow check is not joined by another
    let checking: number | undefined

    // A hash is a place in the selected result (a sub tab, a line of a file), so it goes with that result.
    const hashFor = (change: Partial<SearchAddress>) => 'selected' in change ? '' : route.hash

    // where the address with the change leads, in this tab
    function locationFor(change: Partial<SearchAddress>) {
        return stayInTab({ query: queryOf({ ...address.value, ...change }), hash: hashFor(change) }, tabs.activeId.value)
    }

    function go(change: Partial<SearchAddress>, replace = false) {
        return replace ? router.replace(locationFor(change)) : router.push(locationFor(change))
    }

    async function fetchResults(target: SearchAddress): Promise<SearchResults> {
        if (target.group) {
            return resultsFrom([{ group: target.group, answer: await fetchAnswer(target, { limit: pageSize, index: 0, group: target.group }, monitoredFetch) }])
        }
        // one request per group, so that every group has its first results. If one fails the search failed.
        return resultsFrom(await Promise.all(searchGroups.map(async ({ id }) =>
            ({ group: id, answer: await fetchAnswer(target, { limit: allPerGroup, index: 0, group: id }, monitoredFetch) }))))
    }

    // `fresh` asks Mokapi even if the tab still has the results
    async function load(target: SearchAddress, fresh = false) {
        const mine = ++latest
        const tab = tabs.activeId.value
        failure.value = undefined
        loadMoreFailure.value = undefined
        loadingMore.value = false
        newCount.value = 0
        scrollTop.value = 0
        if (!isSearchable(target.text)) {
            results.value = undefined
            loading.value = false
            return
        }
        const remembered = fresh || tab === null ? undefined : recallSearch(tab, resultsKey(target))
        if (remembered) {
            results.value = remembered.results
            scrollTop.value = remembered.scrollTop
            loading.value = false
            // the tab was away, events can have arrived (the number isn't remembered)
            void checkForNewResults()
            return
        }
        loading.value = true
        try {
            const found = await fetchResults(target)
            if (mine === latest) {
                results.value = found
                remember(tab, target)
            }
        } catch (e) {
            if (mine === latest) {
                failure.value = failureOf(e)
            }
        } finally {
            if (mine === latest) {
                loading.value = false
            }
        }
    }

    // An answer can come after its tab was closed: the memory of a closed tab is dropped, and the next tab takes its id.
    function remember(tab: number | null, target: SearchAddress) {
        if (tab !== null && results.value && tabs.tabs.value.some(t => t.id === tab)) {
            rememberSearch(tab, { addressKey: resultsKey(target), results: results.value, scrollTop: scrollTop.value })
        }
    }

    // One request for the recorded events of the search, the answer is counted against the baseline of the shown results.
    // It doesn't count `latest` up, so it never disturbs a search or Load more, and an answer for an older search is dropped.
    // A failed check is ignored, a lost connection shows the banner (see `monitoredFetch`).
    async function checkForNewResults() {
        const baseline = results.value?.baseline
        const mine = latest
        const canCheck = baseline && refreshIntervalSeconds(route) !== undefined && isConnected.value && !loading.value && !failure.value
            && isSearchable(inputText.value) && checking !== mine
        if (!canCheck) {
            return
        }
        checking = mine
        try {
            const answer = await fetchAnswer(address.value, { limit: newResultsLimit(baseline), index: 0, group: 'recorded' }, monitoredFetch)
            if (mine === latest) {
                newCount.value = countNewResults(baseline, answer)
            }
        } catch {
            // the next refresh tries again
        } finally {
            if (checking === mine) {
                checking = undefined
            }
        }
    }

    // The results are checked at every refresh, and also after a reconnect (`fetch.ts` runs all tasks then, with or without auto refresh).
    const task = `search-${++views}`
    refreshManager.add(task, checkForNewResults)
    // The view of another Search tab with the same search stays mounted, so `load` doesn't run. The tabs are active before
    // the router has navigated: a tab of another page, or of another search (the address is still the old one), doesn't check.
    function showsThisSearch(tabPath: string) {
        const { pathname, searchParams } = new URL(tabPath, 'http://dashboard')
        return pathname === route.path && resultsKey(addressOf(Object.fromEntries(searchParams))) === resultsKey(address.value)
    }
    watch(() => tabs.activeId.value, id => {
        const tab = tabs.tabs.value.find(t => t.id === id)
        if (tab?.path && showsThisSearch(tab.path)) {
            void checkForNewResults()
        }
    })

    // the results follow the text and the filters, not the selection
    watch(() => resultsKey(address.value), () => load(address.value), { immediate: true })

    async function loadMore() {
        const group = address.value.group
        const loaded = group ? results.value?.groups[group] : undefined
        if (!group || !loaded || loading.value || loadingMore.value) {
            return
        }
        const mine = latest
        const target = address.value
        const tab = tabs.activeId.value
        loadingMore.value = true
        loadMoreFailure.value = undefined
        try {
            const answer = await fetchAnswer(target, { limit: pageSize, index: loaded.pages, group }, monitoredFetch)
            if (mine === latest) {
                results.value = appendPage(results.value!, group, answer)
                remember(tab, target)
            }
        } catch (e) {
            if (mine === latest) {
                loadMoreFailure.value = failureOf(e).message
            }
        } finally {
            if (mine === latest) {
                loadingMore.value = false
            }
        }
    }

    function retry() {
        return load(address.value, true)
    }

    // A search that never reached Mokapi has no status and no results. The refresh manager can't repeat it, its task runs at
    // every tick, so it is repeated once when the connection is back, also for Enter and without auto refresh.
    // An HTTP error is an answer of Mokapi and stays.
    watch(isConnected, connected => {
        if (connected && failure.value && failure.value.status === undefined) {
            void retry()
        }
    })

    function rememberScrollPosition(top: number) {
        scrollTop.value = top
        const tab = tabs.activeId.value
        if (tab !== null) {
            rememberScroll(tab, resultsKey(address.value), top)
        }
    }

    // Puts the text into the address. The same text searches again: the list doesn't refresh by itself, the new results
    // are announced and **Show** and **Search again** load them.
    function searchNow() {
        clearTimeout(debounce)
        if (queryProblem(inputText.value)) {
            return Promise.resolve()
        }
        if (inputText.value === committed) {
            return retry()
        }
        committed = inputText.value
        // a new text asks for other results, the selected one belongs to the old ones
        return go({ text: inputText.value, selected: undefined })
    }

    watch(inputText, text => {
        clearTimeout(debounce)
        if (text === committed) {
            return
        }
        if (text === '') {
            void searchNow()
        } else {
            debounce = setTimeout(searchNow, debounceMs)
        }
    })

    // Back, a link or another tab brings another text
    watch(() => address.value.text, text => {
        if (text !== committed) {
            clearTimeout(debounce)
            committed = text
            inputText.value = text
        }
    })

    function clearText() {
        inputText.value = ''
        return searchNow()
    }

    function searchFor(text: string) {
        inputText.value = text
        return searchNow()
    }

    const setGroup = (group: GroupChoice) => go({ group })
    const setProtocol = (protocol: string) => go({ protocol })
    const clearFilter = () => go({ group: '', protocol: '' })

    const state = computed(() => searchState({
        inputText: inputText.value, address: address.value, results: results.value, loading: loading.value, failure: failure.value, connected: isConnected.value,
    }))
    const chips = computed(() => chipsOf(results.value, address.value.group))
    const protocols = computed(() => protocolOptions(results.value, address.value.protocol))

    const sections = computed(() => {
        const now = Date.now()
        return sectionsOf(results.value ?? { facets: { group: [], protocol: [] }, groups: {} }, address.value.group)
            .map(section => ({ ...section, rows: section.items.map(item => searchRow(item, now)!) }))
    })
    // the order of the list as it is shown, which Previous, Next and the arrow keys follow
    const keys = computed(() => sections.value.flatMap(section => section.rows.map(row => row.key)))

    const selectedKey = computed(() => address.value.selected)
    const selectedTarget = computed(() => selectedKey.value === undefined ? undefined : parseSearchKey(selectedKey.value))
    // the result of the list that is selected, none for a link to a result that is not on the page
    const selectedItem = computed(() => sections.value.flatMap(section => section.items).find(item => searchKey(item) === selectedKey.value))

    const select = (key: string | undefined) => key === selectedKey.value ? Promise.resolve() : go({ selected: key }, true)

    // strictly the neighbour in the list: a result that is not in it has none
    const neighbourKey = (direction: 'previous' | 'next') => adjacentId(keys.value, selectedKey.value, direction === 'previous' ? 'up' : 'down')
    const neighbours = computed(() => ({ previous: neighbourKey('previous') !== undefined, next: neighbourKey('next') !== undefined }))

    function step(direction: 'previous' | 'next') {
        const key = neighbourKey(direction)
        return key === undefined ? Promise.resolve() : select(key)
    }

    // A plain click selects the result. Ctrl/Cmd and the middle button follow the link of the row, and so does a click that
    // ends a selection of text.
    function onRowClick(e: MouseEvent, key: string) {
        if (isPlainClick(e) && !getSelection()?.toString()) {
            e.preventDefault()
            return select(key)
        }
        return Promise.resolve()
    }

    // where a link leads that selects the result: the rows and the method buttons of the path view
    const selectionLocation = (key: string) => locationFor({ selected: key })

    // The keys belong to the search only while a result is selected. A field keeps its own keys (see logKeyAction).
    function onKeydown(e: KeyboardEvent) {
        const action = logKeyAction(e, { panelOpen: selectedKey.value !== undefined, popoverOpen: false })
        if (action === 'close-panel') {
            e.preventDefault()
            void select(undefined)
        } else if (action === 'up' || action === 'down') {
            e.preventDefault()
            void step(action === 'up' ? 'previous' : 'next')
        }
    }
    watch(() => selectedKey.value !== undefined, selected => {
        if (selected) {
            window.addEventListener('keydown', onKeydown)
        } else {
            window.removeEventListener('keydown', onKeydown)
        }
    }, { immediate: true })

    onUnmounted(() => {
        refreshManager.remove(task)
        clearTimeout(debounce)
        window.removeEventListener('keydown', onKeydown)
    })

    // no notice without auto refresh, also if it was there before the interval left the address
    const newResults = computed(() => refreshIntervalSeconds(route) === undefined ? 0 : newCount.value)
    const noticeText = computed(() => newResults.value > 0 ? newResultsText(newResults.value) : undefined)

    return {
        newResults, newResultsText: noticeText,
        address, inputText, state, chips, protocols, sections, keys, loading, loadingMore, loadMoreFailure,
        searchNow, clearText, searchFor, setGroup, setProtocol, clearFilter, retry, loadMore,
        scrollTop, rememberScroll: rememberScrollPosition,
        selectedKey, selectedTarget, selectedItem, select, neighbours, step, onRowClick, selectionLocation,
    }
}
