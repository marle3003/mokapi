import { computed, nextTick, onUnmounted, useTemplateRef, watch, type ComponentPublicInstance } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { stayInTab } from '@/composables/dashboard-tabs'
import {
    adjacentId, isPlainClick, isShadowedSelection, isStepBefore, logKeyAction, neighbourDirections, neighbourId, pageState, selectedLogId, withSelection,
    type Neighbour, type Neighbours,
} from '@/composables/log-selection'
import { useLogRole } from '@/composables/log-role'
import { useTabs } from '@/composables/use-tabs'

// Connects the selection of a log (query key `request`, `message`, `job` or `event`) with the router and the
// keyboard. The selected row is in the address, so a link opens the panel. A selection replaces the
// history entry: stepping through rows is not navigation.
//
// The role of the log in the frame of a service (see `LogRole`) decides what it does. A log that only opens has no
// selection and no keys, a click adds a history step in the dashboard tab. A log of links has none either, a click goes to the
// page of the row. A log that owns the selection, or has no role, replaces the step. `close` leads back to the log without selection: Back if that is the step before,
// otherwise it replaces the step.
export function useLogSelection(key: string, log: {
    // the rows of the current page, top to bottom
    ids: () => string[]
    // a log with a filter popover closes it with Escape before the panel
    popoverOpen?: () => boolean
    closePopover?: () => void
    // called after an arrow key or Newer and Older moved the selection, and to show the row of a direct link
    onMoved: () => void
    // the page of the log, which a log that only opens passes on to the log that shows the request
    page?: () => number
}) {
    const route = useRoute()
    const router = useRouter()
    const role = useLogRole()
    const hasSelection = role !== 'opener' && role !== 'link'
    const tabs = hasSelection ? undefined : useTabs()

    const selectedId = computed(() => hasSelection ? selectedLogId(route.query, key) : undefined)

    function select(id: string | undefined) {
        return router.replace({ query: withSelection(route.query, key, id), hash: route.hash })
    }

    // the step to the request is Back's way back to the log. A view that knows the page of the row better than the paging
    // does (the bars of a job) names it.
    function openAsStep(id: string, page = log.page?.() ?? 1) {
        const location = { query: withSelection(route.query, key, id), hash: route.hash, state: pageState(page) }
        return router.push(stayInTab(location, tabs?.activeId.value ?? null))
    }

    // The step before is the log without selection if the user came from it: a plain `replace` would leave it in
    // the history twice.
    function close() {
        const target = { query: withSelection(route.query, key, undefined), hash: route.hash }
        return isStepBefore(router, target) ? router.back() : router.replace(target)
    }

    // the page of the row is the link in it, wherever in the row the click is
    function followLink(e: MouseEvent) {
        const link = (e.currentTarget as Element | null)?.querySelector('a')
        const path = link && tabs?.dashboardPathOf(link)
        if (!path) {
            return undefined
        }
        // an object location keeps query and hash apart from the path
        const { path: pathname, query, hash } = router.resolve(path)
        return router.push(stayInTab({ path: pathname, query, hash }, tabs?.activeId.value ?? null))
    }

    // resolves once the row is selected, undefined if the click doesn't select it
    function onRowClick(e: MouseEvent, id: string) {
        // selecting text of a row is not selecting the row
        if (isPlainClick(e) && !getSelection()?.toString()) {
            if (role === 'link') {
                return followLink(e)
            }
            return role === 'opener' ? openAsStep(id) : select(id)
        }
    }

    function onLinkClick(e: MouseEvent) {
        if (isPlainClick(e)) {
            e.preventDefault()
        }
    }

    function moveTo(id: string | undefined) {
        select(id)
        log.onMoved()
    }

    // what the buttons Newer and Older of the panel can do
    const neighbours = computed<Neighbours>(() => ({
        newer: adjacentId(log.ids(), selectedId.value, neighbourDirections.newer) !== undefined,
        older: adjacentId(log.ids(), selectedId.value, neighbourDirections.older) !== undefined,
    }))

    function selectNeighbour(neighbour: Neighbour) {
        const id = adjacentId(log.ids(), selectedId.value, neighbourDirections[neighbour])
        if (id) {
            moveTo(id)
        }
    }

    function onKeydown(e: KeyboardEvent) {
        const action = logKeyAction(e, { panelOpen: selectedId.value !== undefined, popoverOpen: log.popoverOpen?.() ?? false })
        if (!action) {
            return
        }
        e.preventDefault()
        switch (action) {
            case 'close-popover': log.closePopover?.(); break
            case 'close-panel': close(); break
            default:
                moveTo(neighbourId(log.ids(), selectedId.value, action))
        }
    }

    // A link with the selection of two logs opens the one of higher priority, the other is dropped.
    watch(() => isShadowedSelection(route.query, key), (shadowed) => {
        if (shadowed && hasSelection) {
            select(undefined)
        }
    }, { immediate: true })

    // The log that owns the selection shows the row of a direct link, which may be out of view in the narrow left side, once.
    if (role === 'owner') {
        const stop = watch(() => selectedId.value !== undefined && log.ids().includes(selectedId.value), (found) => {
            if (found) {
                log.onMoved()
                stop()
            }
        }, { flush: 'post' })
    }

    // The keys belong to the log only while its panel is open.
    watch(() => selectedId.value !== undefined, (open) => {
        if (open) {
            window.addEventListener('keydown', onKeydown)
        } else {
            window.removeEventListener('keydown', onKeydown)
        }
    }, { immediate: true })
    onUnmounted(() => window.removeEventListener('keydown', onKeydown))

    return { selectedId, select, close, onRowClick, onLinkClick, openAsStep, neighbours, selectNeighbour }
}

// The `<table>` of a log whose template ref `name` is on a component such as EventTable.
export function useTableElement(name: string) {
    const table = useTemplateRef<ComponentPublicInstance>(name)
    return computed<HTMLElement | null>(() => table.value?.$el ?? null)
}

// After an arrow key the selected row may be out of view.
export function scrollSelectedRowIntoView(table: HTMLElement | null | undefined) {
    return nextTick(() => table?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }))
}
