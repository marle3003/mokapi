import { useRoute } from 'vue-router'
import { stayInTab } from '@/composables/dashboard-tabs'
import { selectionLink, systemStartupLink, type ApiSelection, type StoreSelection } from '@/composables/system-sides'
import { useTabs } from '@/composables/use-tabs'

// The addresses of the System view for its links. A click browses in its dashboard tab, also if another tab shows the view,
// and the other query parameters (the refresh interval) go along.
export function useSystemLinks() {
  const route = useRoute()
  const { activeId } = useTabs()
  return {
    to: (selection: ApiSelection | StoreSelection | { kind: 'overview' }) => stayInTab(selectionLink(selection, route.query), activeId.value),
    startup: () => stayInTab(systemStartupLink(route.query), activeId.value),
  }
}
