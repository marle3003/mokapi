import { useRoute, type RouteLocationRaw } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { stayInTab } from '@/composables/dashboard-tabs'
import { useTabs } from '@/composables/use-tabs'

// The addresses of the Configs view. A click on them stays in its dashboard tab, also if another tab shows the file.
// Only the refresh interval goes along, the view can be left from a page with a query of its own (the search).
export function useConfigLinks() {
    const route = useRoute()
    const { activeId } = useTabs()
    const link = (name: 'config' | 'configs', params: Record<string, string>): RouteLocationRaw => {
        const { refresh } = route.query
        return stayInTab({ name: getRouteName(name).value, params, query: refresh === undefined ? {} : { refresh } }, activeId.value)
    }
    return {
        file: (id: string) => link('config', { id }),
        list: () => link('configs', {}),
    }
}
