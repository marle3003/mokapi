import { computed, ref, watch } from 'vue'
import type { RouteLocationNormalized } from 'vue-router'
import { useRouter } from '@/router'
import { getRouteName, useDashboard } from '@/composables/dashboard'
import { routeTitle } from '@/composables/route-title'
import { routeLabel, routeMethod } from '@/composables/route-label'
import { configName } from '@/composables/config-names'
import { useLocalStorage } from '@/composables/local-storage'
import {
    activateTab, closeTab, dashboardTabOf, emptyTabs, findTabOnPage, maxTabs, openTab, restoreTabs, showPath, tabIdentity, tabTarget, tabTitle, type Tab, type TabsState,
} from '@/composables/dashboard-tabs'
import { forgetClosedTabs } from '@/composables/search-memory'
import { maxTabsThatFit } from '@/composables/tabs-fit'

export interface PathInfo {
    // short name shown in the tab and the pinned entry
    label: string
    // full title of the page, the tooltip
    title: string
    method?: string
}

export interface TabInfo extends PathInfo {
    id: number
    path: string
}

// Connects the tab logic with the router: every navigation (click, back/forward, deep link,
// keyboard shortcut) ends in the afterEach hook, so the tabs follow the URL in one place.
function createTabs() {
    const router = useRouter()
    const { getMode } = useDashboard()
    const mode = getMode()
    const state = useLocalStorage<TabsState>(mode === 'live' ? 'dashboard-tabs' : 'dashboard-demo-tabs', emptyTabs(), { sync: false })
    const rowWidth = ref(Infinity)
    const capacity = computed(() => Math.min(maxTabs, maxTabsThatFit(rowWidth.value)))

    const activeTab = computed(() => state.value.tabs.find(t => t.id === state.value.active))

    // The Overview is the start URL of the dashboard: /dashboard, or /dashboard-demo in the demo.
    function overviewPath(): string {
        return router.resolve({ name: getRouteName('dashboard').value }).fullPath
    }

    const current = router.currentRoute.value
    state.value = restoreTabs(state.value, current.fullPath, capacity.value, overviewPath())
    // The start URL shows the tab that was active last time, so the address bar has to follow.
    if (activeTab.value && activeTab.value.path !== tabIdentity(current.fullPath)) {
        void router.replace(tabTarget(activeTab.value))
    }

    // what a Search tab remembers goes with the tab: closed, or evicted by a new one
    watch(() => state.value.tabs.map(t => t.id), forgetClosedTabs, { immediate: true })

    router.afterEach((to, _from, failure) => {
        if (failure || !isDashboardRoute(to)) {
            return
        }
        // the history entry of a click in a list names the tab of the list, also for Back and Forward
        state.value = showPath(state.value, to.fullPath, dashboardTabOf(router.options.history.state))
    })

    function isDashboardRoute(route: Pick<RouteLocationNormalized, 'matched'>): boolean {
        return route.matched[0]?.meta.mode === mode
    }

    // The tab is opened here and not by the navigation: when the target is the current route there is none.
    async function openInNewTab(path: string) {
        state.value = openTab(state.value, path, capacity.value)
        await router.push(path)
    }

    // Counts the requests to focus the input of the search, which the view answers whether it is mounted already or not.
    const searchFocus = ref(0)

    // The Search icon and `/`: an open Search tab is shown as it was left (text, filters, selection), otherwise a new tab
    // starts empty. With two Search tabs the active one wins, then the one that was active last.
    async function openSearch() {
        const searchPath = router.resolve({ name: getRouteName('search').value }).path
        const open = findTabOnPage(state.value, searchPath)
        if (open) {
            activate(open.id)
            await router.push(tabTarget(open))
        } else {
            await openInNewTab(searchPath)
        }
        searchFocus.value++
    }

    // The tab's own link navigates, the state tells which of several tabs with that path is meant.
    function activate(id: number) {
        state.value = activateTab(state.value, id)
    }

    async function close(id: number) {
        const wasActive = state.value.active === id
        state.value = closeTab(state.value, id, overviewPath())
        if (wasActive) {
            await router.push(tabTarget(activeTab.value!))
        }
    }

    // Path of the dashboard route a link points to, undefined for every other link.
    function dashboardPathOf(link: HTMLAnchorElement): string | undefined {
        if (link.target === '_blank' || link.origin !== window.location.origin) {
            return undefined
        }
        const base = router.options.history.base
        const resolved = router.resolve(link.pathname.slice(base.length) + link.search + link.hash)
        return isDashboardRoute(resolved) ? resolved.fullPath : undefined
    }

    // Label, tooltip and method badge of a path, for tabs and pinned entries alike.
    function describe(path: string): PathInfo {
        const route = router.resolve(path)
        // the address of a file has its id only, its tab and pinned entry are named after the file
        const file = configName(route)
        const title = file === undefined ? tabTitle(routeTitle(route)) : `Config - ${file}`
        return {
            label: file ?? routeLabel(route.name, route.params) ?? title,
            title,
            method: routeMethod(route.name, route.params),
        }
    }

    // `path` is where the tab leads to, including its sub tab; label and title only depend on the route.
    function describeTab(tab: Tab): TabInfo {
        const path = tabTarget(tab)
        return { id: tab.id, path, ...describe(path) }
    }

    return {
        tabs: computed(() => state.value.tabs.map(describeTab)),
        activeId: computed(() => state.value.active),
        setRowWidth: (width: number) => { rowWidth.value = width },
        openInNewTab,
        openSearch,
        searchFocus,
        activate,
        close,
        dashboardPathOf,
        describe,
    }
}

let tabs: ReturnType<typeof createTabs> | undefined

export function useTabs() {
    tabs ??= createTabs()
    return tabs
}
