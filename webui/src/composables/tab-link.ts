import { useRoute, type RouteLocationRaw } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { stayInTab } from '@/composables/dashboard-tabs'
import { useTabs } from '@/composables/use-tabs'

// The address of a dashboard page by its route name. A click on it stays in its dashboard tab, also if another tab shows the page.
// Only the refresh interval goes along, the view can be left from a page with a query of its own (the search).
export function useTabLink() {
    const route = useRoute()
    const { activeId } = useTabs()
    return (name: string, params: Record<string, string> = {}): RouteLocationRaw => {
        const { refresh } = route.query
        return stayInTab({ name: getRouteName(name).value, params, query: refresh === undefined ? {} : { refresh } }, activeId.value)
    }
}
