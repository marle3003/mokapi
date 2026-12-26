import type { LocationQuery, LocationQueryRaw, RouteLocationRaw, Router } from 'vue-router'

export type LogKeyAction = 'up' | 'down' | 'close-popover' | 'close-panel'

// The logs of a view that keep their selected row in the URL, by priority: a view holds one selection
// at a time, and with several keys in the address the first one wins.
export const selectionKeys = ['message', 'request', 'job', 'event']

// The selected row of a log is in the URL (`?request=<id>`, `?message=<id>`, `?job=<id>`, `?event=<id>` of the
// Timeline and the overview: the query key says which log), so a link opens the panel. A key below a selected key of higher priority has none.
export function selectedLogId(query: LocationQuery, key: string): string | undefined {
    const index = selectionKeys.indexOf(key)
    if (index > 0 && selectionKeys.slice(0, index).some(higher => rawId(query, higher))) {
        return undefined
    }
    return rawId(query, key)
}

// A key in the address that selects nothing because a key of higher priority is selected.
export function isShadowedSelection(query: LocationQuery, key: string): boolean {
    return rawId(query, key) !== undefined && selectedLogId(query, key) === undefined
}

export function rawId(query: LocationQuery, key: string): string | undefined {
    const value = query[key]
    const id = Array.isArray(value) ? value[0] : value
    return id || undefined
}

// The query with the selected row, other parameters (refresh) stay. A selected row removes the
// selection of the other logs. Without id only the key itself is removed.
export function withSelection(query: LocationQuery, key: string, id: string | undefined): LocationQueryRaw {
    const result: LocationQueryRaw = { ...query }
    if (id === undefined) {
        delete result[key]
    } else {
        selectionKeys.forEach(other => delete result[other])
        result[key] = id
    }
    return result
}

// The query without the selection of any log.
export function withoutSelection(query: LocationQuery): LocationQueryRaw {
    const rest: LocationQueryRaw = { ...query }
    selectionKeys.forEach(key => delete rest[key])
    return rest
}

// A click on a row of a log that only opens (see `LogRole`) adds a history step and passes the page of its paging
// in the history state, so that the log that shows the request starts on the same page.
const pageKey = 'logPage'

export function pageState(page: number): Record<string, number> {
    return { [pageKey]: page }
}

function pageOf(historyState: unknown): number | undefined {
    const page = (historyState as Record<string, unknown> | null | undefined)?.[pageKey]
    return typeof page === 'number' && page >= 1 ? page : undefined
}

// The router keeps the address of the step before the current one in the history state (`back`). It stays
// when the selection replaces the step, so it tells whether Back leads to `target`.
export function isStepBefore(router: Router, target: RouteLocationRaw): boolean {
    const before = (router.options.history.state as { back?: unknown } | null | undefined)?.back
    return typeof before === 'string' && router.resolve(before).fullPath === router.resolve(target).fullPath
}

// The page that the step brought along, only if the step before is the place of the log without the selection (the
// entry that the user clicked in). Once the log shows another place (the entry was removed from the filter) the page doesn't apply.
export function openedPage(router: Router, query: LocationQuery, hash: string): number | undefined {
    return isStepBefore(router, { query: withoutSelection(query), hash }) ? pageOf(router.options.history.state) : undefined
}

// The buttons of the detail panel that step through the log: newer rows are above
export type Neighbour = 'newer' | 'older'
export type Neighbours = Record<Neighbour, boolean>

export const neighbourDirections: Record<Neighbour, 'up' | 'down'> = { newer: 'up', older: 'down' }

// The row next to the current one, none at the end of the page or if the current row is not on it.
export function adjacentId(ids: string[], currentId: string | undefined, direction: 'up' | 'down'): string | undefined {
    const index = currentId === undefined ? -1 : ids.indexOf(currentId)
    return index < 0 ? undefined : ids[index + (direction === 'down' ? 1 : -1)]
}

// The row above or below the current one. It stops at the first and last row, and selects the first
// row when the current row is not on the page. While the page has no rows yet (the panel opened from
// a link before the table loaded) the current row stays selected.
export function neighbourId(ids: string[], currentId: string | undefined, direction: 'up' | 'down'): string | undefined {
    if (currentId === undefined || !ids.includes(currentId)) {
        return ids[0] ?? currentId
    }
    return adjacentId(ids, currentId, direction) ?? currentId
}

// What a key press means for an open log. A key that something handled before (the arrow keys of a list
// beside it) is not ours. Keys typed into a field or inside an open dialog, with a
// modifier or while composing text are not ours (like the shortcuts of the dashboard). Escape closes
// an open popover before the panel.
export function logKeyAction(event: KeyboardEvent, state: { panelOpen: boolean, popoverOpen: boolean }): LogKeyAction | undefined {
    if (event.defaultPrevented || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || isOwnedByTarget(event.target)) {
        return undefined
    }
    switch (event.key) {
        case 'ArrowDown': return state.panelOpen ? 'down' : undefined
        case 'ArrowUp': return state.panelOpen ? 'up' : undefined
        case 'Escape':
            if (state.popoverOpen) {
                return 'close-popover'
            }
            return state.panelOpen ? 'close-panel' : undefined
    }
    return undefined
}

// The keys belong to the element: a field uses them for typing, a dialog for its own handling.
function isOwnedByTarget(target: EventTarget | null): boolean {
    const element = target as HTMLElement | null
    return ['INPUT', 'TEXTAREA', 'SELECT'].includes(element?.tagName ?? '')
        || element?.isContentEditable === true
        || element?.closest?.('.modal') != null
}

// A click that opens a new tab (Ctrl/Cmd, middle button) is not a click on the row: the link keeps its address.
export function isPlainClick(e: MouseEvent): boolean {
    return e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey
}

type Location = { path: string, hash: string, query: LocationQuery }

// Selecting, stepping through and closing rows replaces the address, but is not navigation: the
// page keeps its scroll position.
export function isOnlySelectionChange(to: Location, from: Location): boolean {
    if (to.path !== from.path || to.hash !== from.hash) {
        return false
    }
    const changed = [...new Set([...Object.keys(to.query), ...Object.keys(from.query)])]
        .filter(key => String(to.query[key]) !== String(from.query[key]))
    return changed.length > 0 && changed.every(key => selectionKeys.includes(key))
}
