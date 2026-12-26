import type { LocationQuery, RouteLocationRaw } from 'vue-router'
import { httpOperationRoute, httpPathRoute, serviceRoute } from './breadcrumb'
import { getRouteName } from './dashboard'
import { searchKey, type SearchTarget } from './search-key'
import { baselineOf, type Baseline } from './search-new-results'
import { fullViewOf, timelineProtocols } from './timeline'

// The logic of the search view that doesn't need a component: address, requests, answers, chips and the state to show.
// `useSearch` (use-search.ts) puts it together, `searchRow` (search-row.ts) is one line of the list.

export type SearchGroup = 'recorded' | 'defined' | 'files'
// the chip All has no group
export type GroupChoice = SearchGroup | ''

export const searchGroups: readonly { id: SearchGroup, label: string }[] = [
    { id: 'recorded', label: 'Recorded' },
    { id: 'defined', label: 'Defined' },
    { id: 'files', label: 'Files' },
]

const groupLabel = (group: SearchGroup) => searchGroups.find(g => g.id === group)!.label

// Typed text is searched 1 s after the last key, or at once with Enter.
const minSearchLength = 3
export const debounceMs = 1000
// All lists 6 results of each group, a chip pages by 20
export const allPerGroup = 6
export const pageSize = 20

// The start state offers three queries to click. They name no service, topic or file, only what every Mokapi has: the failed
// requests it recorded, the GET operations and requests of any HTTP API, and its configuration files. A real Mokapi was asked
// with each of them (all three find results in a configuration with a GET operation, a failed request and a file).
export const exampleQueries: readonly { query: string, hint: string }[] = [
    { query: '+statusCode:>=400 +type:event', hint: 'Requests that were answered with an error' },
    { query: 'method:GET', hint: 'GET operations and the GET requests that were sent' },
    { query: 'type:config', hint: 'Your configuration files' },
]

// What the address of the search holds: text, filters and the key of the selected result (see search-key.ts). Other
// parameters of old links (`type`, `index`) are not read, such a link opens the search with its text only.
export interface SearchAddress {
    text: string
    group: GroupChoice
    protocol: string
    selected?: string
}

function first(value: LocationQuery[string] | undefined): string {
    return (Array.isArray(value) ? value[0] : value) ?? ''
}

export function addressOf(query: LocationQuery): SearchAddress {
    const group = first(query.group)
    return {
        text: first(query.q),
        group: searchGroups.some(g => g.id === group) ? group as SearchGroup : '',
        protocol: first(query.protocol),
        selected: first(query.selected) || undefined,
    }
}

export function queryOf(address: SearchAddress): Record<string, string> {
    const query: Record<string, string> = {}
    if (address.text) {
        query.q = address.text
    }
    if (address.group) {
        query.group = address.group
    }
    if (address.protocol) {
        query.protocol = address.protocol
    }
    if (address.selected) {
        query.selected = address.selected
    }
    return query
}

// Two addresses with the same key ask for the same results, the selection is not part of it.
export function resultsKey({ text, group, protocol }: SearchAddress): string {
    return JSON.stringify([text, group, protocol])
}

export function searchPath(address: SearchAddress, page: { limit: number, index: number, group?: SearchGroup }): string {
    let path = `/api/search/query?q=${encodeURIComponent(address.text)}&limit=${page.limit}`
    if (page.index > 0) {
        path += `&index=${page.index}`
    }
    if (page.group) {
        path += `&group=${page.group}`
    }
    if (address.protocol) {
        path += `&protocol=${encodeURIComponent(address.protocol)}`
    }
    return path
}

// A text that the server can't read. The dashboard finds the two that it can name, before the request, because
// the index gives no position (any other text it can't read ends in a 400).
export interface QueryProblem {
    title: string
    hint: string
}

const startsAgain = 'The search starts as soon as the query is complete.'

export function queryProblem(text: string): QueryProblem | undefined {
    // a quote with a backslash in front of it is part of a word
    const withoutEscapes = text.replace(/\\./g, '')
    if (withoutEscapes.split('"').length % 2 === 0) {
        return { title: 'A quote is not closed', hint: `Close it with " or remove it. ${startsAgain}` }
    }
    const field = withoutEscapes.replace(/"[^"]*"/g, '""').split(/\s+/).map(word => /^[+-]?([\w.]+:)$/.exec(word)?.[1]).find(Boolean)
    if (field) {
        return { title: `"${field}" needs a value`, hint: `Add what the field should contain, or remove it. ${startsAgain}` }
    }
    return undefined
}

export function isSearchable(text: string): boolean {
    return text.length >= minSearchLength && !queryProblem(text)
}

// An item of the answer: a recorded result has its event, as `/api/events` lists it.
export interface SearchResultItem extends SearchItem {
    event?: ServiceEvent
}

// The answer of `/api/search/query`, `results` is null if nothing is found.
export interface SearchAnswer {
    results: SearchResultItem[] | null
    facets?: { [name: string]: SearchFacet[] } | null
    total: number
}

// The loaded results of one group: `total` is what the search found, `pages` how many pages are loaded.
export interface GroupResults {
    items: SearchResultItem[]
    total: number
    pages: number
}

// What the list shows: All has the first results of every group, a chip the loaded pages of its group.
export interface SearchResults {
    // the numbers of the chips (`group`) and of the select (`protocol`)
    facets: { group: SearchFacet[], protocol: SearchFacet[] }
    groups: Partial<Record<SearchGroup, GroupResults>>
    // the first page of Recorded, what new results are measured against. None for a search of Defined or Files.
    baseline?: Baseline
}

// Why a search did not return results. A 400 is a query that the server can't read.
export class SearchFailure extends Error {
    constructor(message: string, readonly status?: number) {
        super(message)
    }
}

const hasView = (item: SearchResultItem) => searchKey(item) !== undefined

function groupResults(answer: SearchAnswer, pages: number, items = answer.results ?? []): GroupResults {
    return { items: items.filter(hasView), total: answer.total, pages }
}

function facetsOf(answer: SearchAnswer): SearchResults['facets'] {
    return { group: answer.facets?.group ?? [], protocol: answer.facets?.protocol ?? [] }
}

// One answer per group (All asks all three), the numbers are those of the first. The three requests can see different
// states while events arrive, so a number can differ from its list for a moment.
export function resultsFrom(answers: { group: SearchGroup, answer: SearchAnswer }[]): SearchResults {
    const recorded = answers.find(a => a.group === 'recorded')
    return {
        facets: facetsOf(answers[0].answer),
        groups: Object.fromEntries(answers.map(({ group, answer }) => [group, groupResults(answer, 1)])),
        baseline: recorded && baselineOf(recorded.answer),
    }
}

// The next page of a chip. New events move the pages, so a result that is listed already is not listed twice. The baseline
// stays that of the first page: after evictions the second page can skip events, and its oldest time would announce them as new.
export function appendPage(results: SearchResults, group: SearchGroup, answer: SearchAnswer): SearchResults {
    const loaded = results.groups[group]!
    const listed = new Set(loaded.items.map(searchKey))
    const added = (answer.results ?? []).filter(item => !listed.has(searchKey(item)))
    return {
        ...results,
        facets: facetsOf(answer),
        groups: { ...results.groups, [group]: groupResults(answer, loaded.pages + 1, [...loaded.items, ...added]) },
    }
}

export interface SearchChip {
    id: GroupChoice
    label: string
    // none before the first answer
    count: number | undefined
    selected: boolean
    // a chip without results, unless it is the selected one: the filter can be left
    disabled: boolean
}

// The numbers follow the query and the protocol (facet `group`), All is their sum.
export function chipsOf(results: SearchResults | undefined, selected: GroupChoice): SearchChip[] {
    const count = (group: SearchGroup) => results && (results.facets.group.find(f => f.value === group)?.count ?? 0)
    const total = results && searchGroups.reduce((sum, g) => sum + count(g.id)!, 0)
    const chip = (id: GroupChoice, label: string, n: number | undefined): SearchChip =>
        ({ id, label, count: n, selected: id === selected, disabled: n === 0 && id !== selected })
    return [chip('', 'All', total), ...searchGroups.map(g => chip(g.id, g.label, count(g.id)))]
}

export interface ProtocolOption {
    value: string
    label: string
    count: number
}

export const protocolLabel = (protocol: string) => timelineProtocols.find(p => p.id === protocol)?.label ?? protocol

// The numbers follow the query only, so the select keeps its options while a protocol is selected.
export function protocolOptions(results: SearchResults | undefined, selected: string): ProtocolOption[] {
    const options = (results?.facets.protocol ?? []).map(f => ({ value: f.value, label: protocolLabel(f.value), count: f.count }))
    if (selected && !options.some(o => o.value === selected)) {
        options.push({ value: selected, label: protocolLabel(selected), count: 0 })
    }
    return options
}

export interface SearchSection {
    group: SearchGroup
    label: string
    items: SearchResultItem[]
    // what the search found in the group
    total: number
    // All lists only the first results: **Show all N** selects the chip of the group
    showAll: boolean
    // a chip lists more than it has loaded: **Load more**
    hasMore: boolean
}

// The groups of the list in the order they are shown, a group without results has no section.
export function sectionsOf(results: SearchResults, selected: GroupChoice): SearchSection[] {
    return searchGroups
        .filter(g => !selected || g.id === selected)
        .flatMap(g => {
            const loaded = results.groups[g.id]
            if (!loaded || loaded.items.length === 0) {
                return []
            }
            const section = { group: g.id, label: g.label, items: loaded.items, total: loaded.total }
            return [selected
                ? { ...section, showAll: false, hasMore: loaded.items.length < loaded.total }
                : { ...section, showAll: loaded.total > loaded.items.length, hasMore: false }]
        })
}

// Which filters have no result: `No HTTP result in Recorded`.
export function filterText({ group, protocol }: Pick<SearchAddress, 'group' | 'protocol'>): string {
    const what = protocol ? `No ${protocolLabel(protocol)} result` : 'No result'
    return group ? `${what} in ${groupLabel(group)}` : what
}

export interface NoResultsText {
    title: string
    // the text with a wildcard, which finds the words that start with it
    suggestion?: string
    note: string
}

export function noResultsText(text: string): NoResultsText {
    return { title: `Nothing contains "${text}"`, suggestion: wildcardOf(text), note: 'Only whole words are found. Older events are no longer kept.' }
}

// The first word that is wanted, as the start of a word. None if it is a field, already has a wildcard or the like.
function wildcardOf(text: string): string | undefined {
    const word = (text.match(/[+-]?"?[^\s"]+/g) ?? []).find(w => !w.startsWith('-'))?.replace(/^\+?"?/, '')
    return word && !/[:*~^]/.test(word) ? `${word}*` : undefined
}

export type SearchState =
    // nothing typed, or too little: what the search finds, example queries
    | { kind: 'start' }
    // the text can't be read: the search tips are open. The hint is there for the problems that are named before the request.
    | { kind: 'invalid', title: string, hint?: string }
    | { kind: 'searching' }
    | { kind: 'failed', reason: string }
    | ({ kind: 'none' } & NoResultsText)
    | { kind: 'filtered', title: string }
    // `busy`: a search is running, the last results stay. `dimmed`: they are not up to date (searching or connection lost)
    | { kind: 'results', busy: boolean, dimmed: boolean }

export interface SearchStateInput {
    // what the input holds, the address follows it after the debounce
    inputText: string
    address: SearchAddress
    results?: SearchResults
    loading: boolean
    failure?: SearchFailure
    connected: boolean
}

export function searchState({ inputText, address, results, loading, failure, connected }: SearchStateInput): SearchState {
    const problem = queryProblem(inputText)
    if (problem) {
        return { kind: 'invalid', ...problem }
    }
    if (inputText.length < minSearchLength) {
        return { kind: 'start' }
    }
    // while the connection is lost the banner explains it, the results stay
    if (failure && connected) {
        return failure.status === 400 ? { kind: 'invalid', title: "The query can't be read" } : { kind: 'failed', reason: failure.message }
    }
    if (!results) {
        return { kind: 'searching' }
    }
    const found = searchGroups.reduce((sum, g) => sum + (results.groups[g.id]?.total ?? 0), 0)
    if (found === 0) {
        // the results are those of the last search, not of the address
        if (loading) {
            return { kind: 'searching' }
        }
        return address.group || address.protocol ? { kind: 'filtered', title: filterText(address) } : { kind: 'none', ...noResultsText(address.text) }
    }
    return { kind: 'results', busy: loading, dimmed: loading || !connected }
}

// The page that **Open as tab** leads to, none where there is no page: a log entry, a rejected mail and an event that is no
// longer kept (the full view of an event needs its traits). An LDAP entry has no page of its own, the service shows it.
export function openAsTabLocation(target: SearchTarget, event?: ServiceEvent): RouteLocationRaw | undefined {
    switch (target.kind) {
        case 'event': {
            const view = event && event.traits.type !== 'log' ? fullViewOf(event) : undefined
            return view && { name: getRouteName(view.route).value, params: view.params }
        }
        case 'config': return { name: getRouteName('config').value, params: { id: target.id } }
        case 'service': return serviceRoute(target.protocol, target.service)
        case 'path': return target.method ? httpOperationRoute(target.service, target.path, target.method) : httpPathRoute(target.service, target.path)
        case 'entry': return entryLocation(target)
    }
}

const entryRoutes = {
    kafka: { route: 'kafkaTopic', param: 'topic' },
    mqtt: { route: 'mqttTopic', param: 'topic' },
    websocket: { route: 'websocketChannel', param: 'channel' },
    mail: { route: 'smtpMailbox', param: 'name' },
}

function entryLocation(target: Extract<SearchTarget, { kind: 'entry' }>): RouteLocationRaw {
    if (target.protocol === 'ldap') {
        return serviceRoute('ldap', target.service)
    }
    const { route, param } = entryRoutes[target.protocol]
    return { name: getRouteName(route).value, params: { service: target.service, [param]: target.name } }
}
