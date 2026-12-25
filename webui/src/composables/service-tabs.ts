import { computed, nextTick, toValue, type MaybeRefOrGetter } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import { withSelection } from '@/composables/log-selection'

export interface ServiceTab {
  // the hash of the address is `#tab-<id>`, so links to a tab stay valid
  id: string
  label: string
  // the number of entries, only for the tab that lists them
  count?: number
}

export function tabHash(id: string): string {
  return `#tab-${id}`
}

// The tab of the hash. An address without a hash, or with one of a tab the service doesn't have
// (the tab of the webhooks of a service that has none), shows the first tab.
export function activeTabId(hash: string, tabs: Pick<ServiceTab, 'id'>[]): string | undefined {
  return (tabs.find(tab => tabHash(tab.id) === hash) ?? tabs[0])?.id
}

// The id of the tab and of its panel. It differs from the hash, so that selecting a tab doesn't scroll to it.
export function tabElementId(id: string): string {
  return `${id}-tab`
}

export function panelElementId(id: string): string {
  return `${id}-pane`
}

// Where a key moves the selection: the arrows go around, Home and End to the first and the last tab.
const moves = new Map<string, (index: number, count: number) => number>([
  ['ArrowRight', (index, count) => (index + 1) % count],
  ['ArrowLeft', (index, count) => (index - 1 + count) % count],
  ['Home', () => 0],
  ['End', (_, count) => count - 1],
])

export function isTabKey(key: string): boolean {
  return moves.has(key)
}

export function tabForKey(ids: string[], activeId: string, key: string): string | undefined {
  const move = moves.get(key)
  return move && ids[move(ids.indexOf(activeId), ids.length)]
}

// The dashboard mounts the view again when the hash changes, and shows the tabs once the service is
// loaded. So the tab a key has selected gets the focus as soon as it is there, but only for a short
// while: a view that comes later must not take the focus.
const pendingFocusMs = 5000
let pendingFocus: { id: string, requestedAt: number } | undefined

export function focusPendingTab(): void {
  if (pendingFocus === undefined) {
    return
  }
  if (Date.now() - pendingFocus.requestedAt > pendingFocusMs) {
    pendingFocus = undefined
    return
  }
  const tab = document.getElementById(tabElementId(pendingFocus.id))
  if (tab) {
    tab.focus()
    pendingFocus = undefined
  }
}

// The tabs of a service view, kept in the hash of the address. `selectionKey` is the parameter of
// the selected row of the log of the view, a tab of its own has no selected row.
export function useServiceTabs(tabs: MaybeRefOrGetter<ServiceTab[]>, selectionKey: string) {
  const route = useRoute()
  const router = useRouter()

  const activeId = computed(() => activeTabId(route.hash, toValue(tabs)))

  // Resolves when the address has changed.
  function select(id: string) {
    return router.replace({ query: withSelection(route.query, selectionKey, undefined), hash: tabHash(id) })
  }

  // Selects the tab a key leads to, moves the focus there and returns it.
  async function selectByKey(key: string): Promise<string | undefined> {
    if (activeId.value === undefined) {
      return undefined
    }
    const id = tabForKey(toValue(tabs).map(tab => tab.id), activeId.value, key)
    if (id !== undefined) {
      pendingFocus = { id, requestedAt: Date.now() }
      await select(id)
      await nextTick()
      focusPendingTab()
    }
    return id
  }

  return { activeId, select, selectByKey }
}
