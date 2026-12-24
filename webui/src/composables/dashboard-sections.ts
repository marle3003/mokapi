import { computed } from 'vue'
import { useDashboard, type Mode } from './dashboard'
import type { AppInfo } from '@/types/dashboard'

// Faker, Playground and Search are only available under these conditions.
export function sectionVisibility(appInfo: AppInfo, mode: Mode) {
    return {
        faker: mode === 'live',
        playground: true,
        search: appInfo.search.enabled && mode !== 'demo',
    }
}

export function useSectionVisibility(appInfo: () => AppInfo) {
    const { getMode } = useDashboard()
    return computed(() => sectionVisibility(appInfo(), getMode()))
}
