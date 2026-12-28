import { computed, onMounted, onUnmounted, reactive, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { useRoute, type RouteLocationNamedRaw, type RouteLocationRaw } from 'vue-router'
import { useRouter } from '@/router'
import { withSelection } from '@/composables/log-selection'

export interface ServiceTab {
  // the hash of the address is `#tab-<id>`, so links to a tab stay valid
  id: string
  label: string
  // the number of entries, only for the tab that lists them
  count?: number
  // the address of the tab, if it has one of its own instead of the hash (the System view). A tab leads there, also if it is the open one.
  to?: RouteLocationRaw
}

export function tabHash(id: string): string {
  return `#tab-${id}`
}

// The tab the view asks for, as long as the service has it: the address of an entry of a list
// (a path, a topic) uses its hash for the sub tabs of the entry, so it can't name the tab of the list.
// Otherwise the tab of the hash. An address without a hash, or with one of a tab the service doesn't
// have (the tab of the webhooks of a service that has none), shows the first tab.
export function activeTabId(hash: string, tabs: Pick<ServiceTab, 'id'>[], requested?: string): string | undefined {
  return (tabs.find(tab => tab.id === requested) ?? tabs.find(tab => tabHash(tab.id) === hash) ?? tabs[0])?.id
}

// The hash that the link to the next entry of a list carries: the address of an entry names its sub tab
// (`#tab-partitions`), and the next topic shows that tab if it has it, otherwise its first one. `tabs` are those
// of the next entry, known from the service, so the tab is right before the entry has loaded.
export function keptSubTab(hash: string, tabs: Pick<ServiceTab, 'id'>[]): string | undefined {
  return tabs.some(tab => tabHash(tab.id) === hash) ? hash : undefined
}

// The id of the tab and of its panel. It differs from the hash, so that selecting a tab doesn't scroll to it.
// The service and its topic have tabs of the same name, so `scope` makes the ids unique per row.
export function tabElementId(scope: string, id: string): string {
  return `${scope}-${id}-tab`
}

export function panelElementId(scope: string, id: string): string {
  return `${scope}-${id}-pane`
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

// The width of the fade at a cut off edge of the tab row, and the room a revealed tab keeps from it.
export const tabFadeWidth = 24

interface Row {
  scrollLeft: number
  clientWidth: number
}

// Where to scroll the row to show the whole tab, out of the fade. A tab that is in view stays where it is.
// A tab wider than the row shows its start.
export function scrollToReveal(row: Row, tab: { offsetLeft: number, offsetWidth: number }, margin = tabFadeWidth): number {
  const start = Math.max(0, tab.offsetLeft - margin)
  if (start < row.scrollLeft) {
    return start
  }
  const end = tab.offsetLeft + tab.offsetWidth + margin
  return end > row.scrollLeft + row.clientWidth ? Math.min(end - row.clientWidth, start) : row.scrollLeft
}

// Where the chevron at a cut off edge scrolls the row to: three quarters of its width, so the tab at the edge is
// still in view afterwards and shows where the user is.
export function scrollTowards(row: Row & { scrollWidth: number }, edge: 'start' | 'end'): number {
  const step = row.clientWidth * 0.75
  return edge === 'start'
    ? Math.max(0, row.scrollLeft - step)
    : Math.min(row.scrollWidth - row.clientWidth, row.scrollLeft + step)
}

// Which edges of the row hide tabs. The browser measures in fractions of a pixel.
export function cutEdges(row: Row & { scrollWidth: number }): { start: boolean, end: boolean } {
  return {
    start: row.scrollLeft > 1,
    end: row.scrollLeft + row.clientWidth < row.scrollWidth - 1,
  }
}

// The row of tabs scrolls when it is too narrow: the selected tab is scrolled into view and the cut off
// edges fade. `update` belongs to the scroll event of the row.
export function useTabRow(row: Ref<HTMLElement | null>, activeId: () => string | undefined) {
  const cut = reactive({ start: false, end: false })
  let observer: ResizeObserver | undefined

  function update() {
    if (row.value) {
      Object.assign(cut, cutEdges(row.value))
    }
  }

  function revealActiveTab() {
    const tab = row.value?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')
    if (row.value && tab) {
      row.value.scrollLeft = scrollToReveal(row.value, tab)
    }
    update()
  }

  watch(activeId, revealActiveTab, { flush: 'post' })
  onMounted(() => {
    revealActiveTab()
    // jsdom has none, there the scroll event is the only trigger
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(update)
      observer.observe(row.value!)
    }
  })
  onUnmounted(() => observer?.disconnect())

  return { cut, update }
}

// The tabs of a service view, kept in the hash of the address. `selectionKey` is the parameter of
// the selected row of the log of the view, a tab of its own has no selected row (none for a view without a log). `requested` is the
// tab the view shows because of its address, see `activeTabId`. `serviceRoute` is set while the address is the
// one of an entry: its hash belongs to the sub tabs of the entry, so a tab of the service leads to the service. A tab with an address
// (`to`) leads to it as a step in the history.
export function useServiceTabs(
  tabs: MaybeRefOrGetter<ServiceTab[]>,
  selectionKey: string | undefined,
  requested?: MaybeRefOrGetter<string | undefined>,
  serviceRoute?: MaybeRefOrGetter<RouteLocationNamedRaw | undefined>,
) {
  const route = useRoute()
  const router = useRouter()

  const activeId = computed(() => activeTabId(route.hash, toValue(tabs), toValue(requested)))

  // Resolves when the address has changed. Leaving an entry is a step in the history, a tab of the service
  // replaces the hash as before.
  function select(id: string) {
    const address = toValue(tabs).find(tab => tab.id === id)?.to
    if (address) {
      return router.push(address)
    }
    const service = toValue(serviceRoute)
    if (service) {
      return router.push({ ...service, hash: tabHash(id) })
    }
    return router.replace({ query: selectionKey === undefined ? route.query : withSelection(route.query, selectionKey, undefined), hash: tabHash(id) })
  }

  // Selects the tab a key leads to and returns it, for the view to move the focus there.
  async function selectByKey(key: string): Promise<string | undefined> {
    if (activeId.value === undefined) {
      return undefined
    }
    const id = tabForKey(toValue(tabs).map(tab => tab.id), activeId.value, key)
    if (id !== undefined) {
      await select(id)
    }
    return id
  }

  return { activeId, select, selectByKey }
}
