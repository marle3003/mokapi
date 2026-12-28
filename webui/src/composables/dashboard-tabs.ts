import { nodeKey } from '@/composables/faker-tree'
import { selectionKeys } from '@/composables/log-selection'
import { sidesOf, type SidesRoute } from '@/composables/service-sides'
import type { RouteLocationNormalizedLoaded, RouteLocationRaw } from 'vue-router'

export const maxTabs = 10

const titlePrefix = 'Dashboard - '

export interface Tab {
    // several tabs can show the same path, so a tab is identified by its own id
    id: number
    path: string
    // the sub tab of the view (`#tab-requests`), so the tab leads back to it; the selected row is not kept
    hash?: string
    // the higher, the more recently the tab was active
    lastActive: number
}

export interface TabsState {
    tabs: Tab[]
    // id of the active tab
    active: number | null
}

export function emptyTabs(): TabsState {
    return { tabs: [], active: null }
}

// Parameters that change how a view looks, not what it shows: the refresh interval is a setting of
// the dashboard, `request`, `message`, `job` and `event` select a row of a log or the Timeline and
// `node` a node of the Faker tree (it is no log selection, so it is not one of the selectionKeys).
const refreshParameter = 'refresh'
const selectionParameters = [...selectionKeys, nodeKey]
const viewStateParameters = [refreshParameter, ...selectionParameters]

// The hash selects a sub tab of the view. Neither it nor a view-state parameter is part of what a
// tab shows.
export function tabIdentity(fullPath: string): string {
    return withoutParameters(fullPath.split('#')[0], viewStateParameters)
}

// Where the tab leads to: its path and the sub tab it was left on.
export function tabTarget(tab: Pick<Tab, 'path' | 'hash'>): string {
    return tab.path + (tab.hash ?? '')
}

function hashOf(fullPath: string): string | undefined {
    const [, hash] = splitAt(fullPath, '#')
    return hash ? `#${hash}` : undefined
}

// Identifies the rendered view: a new key mounts the view again. The routes of a service frame
// (its overview, tabs and entries) share one key, so that the frame with its list stays mounted
// while the user moves inside the service. Other routes follow the URL. The selected row is state
// of the view, so selecting it must keep the view (and the log with its pause and filters, the Faker
// tree with its filter) mounted.
//
// The search, the Jobs page and the Configs view keep one view for every address: text, filters, folders, job and file
// are state of the view, the address only holds them for a link and for Back. The full view of a run (`job`) is another
// page and follows its URL. The System view is one for the overview, every store and the startup values.
const constantViewKeys: Record<string, string> = {
    search: 'search', jobs: 'jobs', configs: 'configs', config: 'configs',
    system: 'system', systemStartup: 'system', systemStores: 'system',
}

export function viewKey(route: SidesRoute & Pick<RouteLocationNormalizedLoaded, 'fullPath'>): string {
    const name = typeof route.name === 'string' ? route.name.replace(/-demo$/, '') : undefined
    if (name && name in constantViewKeys) {
        return constantViewKeys[name]
    }
    const sides = sidesOf(route)
    return sides ? `${sides.type}/${sides.service}` : keyOfUrl(route.fullPath)
}

function keyOfUrl(fullPath: string): string {
    const [pathAndQuery, hash] = splitAt(fullPath, '#')
    const [path, query] = splitAt(withoutParameters(pathAndQuery, selectionParameters), '?')
    return path + (query === undefined ? '' : `?${query}`) + (hash === undefined ? '' : `#${hash}`)
}

function withoutParameters(pathAndQuery: string, names: string[]): string {
    const [path, query] = splitAt(pathAndQuery, '?')
    const rest = (query ?? '').split('&').filter(p => p && !names.includes(p.split('=')[0])).join('&')
    return path + (rest ? `?${rest}` : '')
}

// Opens the path in a new tab, also when another tab shows it already. A tab that doesn't fit into
// the row (`capacity`, at most maxTabs) evicts the least recently active tabs.
export function openTab(state: TabsState, fullPath: string, capacity = maxTabs): TabsState {
    const keep = Math.max(1, Math.min(capacity, maxTabs)) - 1
    const tabs = [...state.tabs]
    while (tabs.length > keep) {
        tabs.splice(tabs.indexOf(leastRecentlyActive(tabs)), 1)
    }
    const tab = { id: nextId(state), path: tabIdentity(fullPath), hash: hashOf(fullPath), lastActive: nextActivity(state) }
    return { tabs: [...tabs, tab], active: tab.id }
}

export function activateTab(state: TabsState, id: number): TabsState {
    if (!state.tabs.some(t => t.id === id)) {
        return state
    }
    const tabs = state.tabs.map(t => t.id === id ? { ...t, lastActive: nextActivity(state) } : t)
    return { tabs, active: id }
}

// The router shows the path (a click, back/forward, a deep link): a tab that shows it is activated,
// otherwise the path takes the place of the active tab. A click in the list of a service names its
// tab (`stayInTab`), then the path is shown there, also if another tab shows it: browsing the entries
// of a service must not jump to another tab. A tab that is closed counts as no tab.
export function showPath(state: TabsState, fullPath: string, listTab?: number): TabsState {
    if (state.tabs.some(t => t.id === listTab)) {
        return showIn(state, listTab!, fullPath)
    }

    const open = findTabShowing(state, fullPath)
    if (open) {
        const shown = open.id === state.active ? state : activateTab(state, open.id)
        return withHash(shown, open, hashOf(fullPath))
    }

    return state.tabs.some(t => t.id === state.active) ? showIn(state, state.active!, fullPath) : openTab(state, fullPath)
}

// The tab shows the path in place of what it showed, and is the active one.
function showIn(state: TabsState, id: number, fullPath: string): TabsState {
    const tabs = state.tabs.map(t => t.id === id ? { ...t, path: tabIdentity(fullPath), hash: hashOf(fullPath), lastActive: nextActivity(state) } : t)
    return { tabs, active: id }
}

// The history state of a click in a list: the tab in which the click happened. Back and Forward bring it
// back, because the state belongs to the history entry. Other links carry none.
const dashboardTabKey = 'dashboardTab'

export function stayInTab(location: RouteLocationRaw, tab: number | null): RouteLocationRaw {
    if (tab === null) {
        return location
    }
    const { state, ...rest } = typeof location === 'string' ? { path: location, state: undefined } : location
    return { ...rest, state: { ...state, [dashboardTabKey]: tab } }
}

export function dashboardTabOf(historyState: unknown): number | undefined {
    const tab = (historyState as Record<string, unknown> | null | undefined)?.[dashboardTabKey]
    return typeof tab === 'number' ? tab : undefined
}

// Another sub tab of the view is selected: the tab leads back to it.
function withHash(state: TabsState, tab: Tab, hash: string | undefined): TabsState {
    if (tab.hash === hash) {
        return state
    }
    return { ...state, tabs: state.tabs.map(t => t.id === tab.id ? { ...t, hash } : t) }
}

// Closing the last tab opens `whenEmpty` (the dashboard always shows something).
export function closeTab(state: TabsState, id: number, whenEmpty?: string): TabsState {
    const index = state.tabs.findIndex(t => t.id === id)
    if (index < 0) {
        return state
    }
    const tabs = state.tabs.filter((_, i) => i !== index)
    if (tabs.length === 0) {
        return whenEmpty === undefined ? emptyTabs() : openTab(emptyTabs(), whenEmpty)
    }
    if (state.active !== id) {
        return { tabs, active: state.active }
    }
    return { tabs, active: tabs[Math.max(0, index - 1)].id }
}

// The saved tabs come back, the URL of the page is added as a tab and activated (or its tab is).
// The start URL (`startPath`) is the exception: it adds no tab and shows the tab that was active
// last time, or the most recently active one if there is no usable active tab. Without saved tabs
// it opens like any other URL.
export function restoreTabs(saved: unknown, urlFullPath: string, capacity = maxTabs, startPath?: string): TabsState {
    const state = withUniqueIds(saved)
    if (state.tabs.length > 0 && tabIdentity(urlFullPath) === startPath) {
        return state.active === null ? activateTab(state, mostRecentlyActive(state.tabs).id) : state
    }
    const open = findTabShowing(state, urlFullPath)
    return open ? withHash(activateTab(state, open.id), open, hashOf(urlFullPath)) : openTab(state, urlFullPath, capacity)
}

// "Dashboard - HTTP Endpoint – Petstore/pet" is shown as "HTTP Endpoint – Petstore/pet".
export function tabTitle(routeTitle: string): string {
    if (routeTitle === 'Dashboard') {
        return 'Overview'
    }
    return routeTitle.startsWith(titlePrefix) ? routeTitle.slice(titlePrefix.length) : routeTitle
}

// The active tab if it shows the path, otherwise the most recently active tab that does.
function findTabShowing(state: TabsState, fullPath: string): Tab | undefined {
    const path = tabIdentity(fullPath)
    return preferActive(state, state.tabs.filter(t => t.path === path))
}

// A tab on the page, whatever it shows of it (the text of a search, its filters): the active tab if it is on it,
// otherwise the most recently active one. `pathname` is the path of the route without query and hash.
export function findTabOnPage(state: TabsState, pathname: string): Tab | undefined {
    return preferActive(state, state.tabs.filter(t => splitAt(t.path, '?')[0] === pathname))
}

function preferActive(state: TabsState, tabs: Tab[]): Tab | undefined {
    return tabs.find(t => t.id === state.active) ?? (tabs.length ? mostRecentlyActive(tabs) : undefined)
}

function nextId(state: TabsState): number {
    return state.tabs.reduce((max, t) => Math.max(max, t.id), 0) + 1
}

function nextActivity(state: TabsState): number {
    return state.tabs.reduce((max, t) => Math.max(max, t.lastActive), 0) + 1
}

function mostRecentlyActive(tabs: Tab[]): Tab {
    return tabs.reduce((most, t) => t.lastActive > most.lastActive ? t : most)
}

function leastRecentlyActive(tabs: Tab[]): Tab {
    return tabs.reduce((least, t) => t.lastActive < least.lastActive ? t : least)
}

function splitAt(value: string, separator: string): [string, string | undefined] {
    const index = value.indexOf(separator)
    return index < 0 ? [value, undefined] : [value.slice(0, index), value.slice(index + 1)]
}

interface SavedTab {
    id?: unknown
    path: string
    hash?: unknown
    lastActive: number
}

// Saved in localStorage, so it may be anything, also tabs of the earlier format: no ids, and the
// active tab is a path. Tabs without a usable id (missing or shared) get a new one.
function withUniqueIds(saved: unknown): TabsState {
    const candidate = saved as { tabs?: unknown, active?: unknown } | undefined
    if (!candidate || !Array.isArray(candidate.tabs) || !candidate.tabs.every(isSavedTab)) {
        return emptyTabs()
    }

    const usableIds = candidate.tabs.map(t => t.id).filter((id): id is number => typeof id === 'number')
    const seen = new Set<number>()
    let nextFreeId = Math.max(0, ...usableIds) + 1
    let active: number | null = null
    const tabs = candidate.tabs.map(t => {
        const id = typeof t.id === 'number' && !seen.has(t.id) ? t.id : nextFreeId++
        seen.add(id)
        if (active === null && (t.id === candidate.active || t.path === candidate.active)) {
            active = id
        }
        return { id, path: t.path, hash: typeof t.hash === 'string' ? t.hash : undefined, lastActive: t.lastActive }
    })
    return { tabs, active }
}

function isSavedTab(value: unknown): value is SavedTab {
    const tab = value as SavedTab | undefined
    return typeof tab?.path === 'string' && typeof tab.lastActive === 'number'
}
