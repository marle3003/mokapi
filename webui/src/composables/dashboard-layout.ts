import { ref } from 'vue'
import { useLocalStorage } from './local-storage'

// A narrow window shows the sidebar as overlay that always starts closed,
// so it has its own state that is not saved.
const overlayOpen = ref(false)

export function useDashboardLayout() {
    const sidebarCollapsed = useLocalStorage<boolean>('dashboard-sidebar-collapsed', false)
    const collapsedGroups = useLocalStorage<string[]>('dashboard-sidebar-collapsed-groups', [])

    function isSidebarOpen(isNarrow: boolean): boolean {
        return isNarrow ? overlayOpen.value : !sidebarCollapsed.value
    }

    function toggleSidebar(isNarrow: boolean) {
        if (isNarrow) {
            overlayOpen.value = !overlayOpen.value
        } else {
            sidebarCollapsed.value = !sidebarCollapsed.value
        }
    }

    function closeOverlay() {
        overlayOpen.value = false
    }

    function isGroupCollapsed(type: string): boolean {
        return collapsedGroups.value.includes(type)
    }

    function toggleGroup(type: string) {
        collapsedGroups.value = isGroupCollapsed(type)
            ? collapsedGroups.value.filter(x => x !== type)
            : [...collapsedGroups.value, type]
    }

    return {
        isSidebarOpen, toggleSidebar, closeOverlay,
        isGroupCollapsed, toggleGroup
    }
}
