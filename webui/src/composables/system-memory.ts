import { sameSelection, selectionKey, selectionOfGroup, storeLabel, type ApiSelection, type StoreSelection, type SystemSelection } from '@/composables/system-sides'

// The numbers of the System view, calculated from `GET /api/system/memory`. They return numbers and what they belong to, the components
// write the sentences. The estimate of an event store only counts what the events keep (see docs/configuration/dashboard-api.md),
// a size when full is a minimum: only stores that already have events know the size of an event.

const sum = (numbers: number[]) => numbers.reduce((total, n) => total + n, 0)

const byName = (a: { name?: string }, b: { name?: string }) => (a.name ?? '').localeCompare(b.name ?? '')

// ---------------------------------------------------------------------------------------------------------------------
// A group and its stores

export function groupBytes(group: EventStoreGroup): number {
  return sum(group.stores.map(store => store.bytes))
}

export function groupEvents(group: EventStoreGroup): number {
  return sum(group.stores.map(store => store.events))
}

// The average size of an event times the maximum. A store without events has no size when full.
export function storeWhenFull(store: EventStoreUsage): number | undefined {
  return store.events > 0 ? Math.round(store.bytes / store.events * store.max) : undefined
}

// A minimum: the stores that have no events add nothing. Unknown if no store has one.
export function storesWhenFull(stores: EventStoreUsage[]): number | undefined {
  const values = stores.map(storeWhenFull).filter((value): value is number => value !== undefined)
  return values.length > 0 ? sum(values) : undefined
}

export function storesOf(groups: EventStoreGroup[]): EventStoreUsage[] {
  return groups.flatMap(group => group.stores)
}

export function groupWhenFull(group: EventStoreGroup): number | undefined {
  return storesWhenFull(group.stores)
}

// The paths, topics and other stores that haven't seen an event yet. A stream without messages doesn't count, it is
// not a path of its own.
export function storesWithoutEvents(group: Pick<EventStoreGroup, 'stores'>): EventStoreUsage[] {
  return group.stores.filter(store => store.events === 0 && store.kind !== 'stream')
}

export interface StoreRows {
  // largest first, of the same size by name
  withEvents: EventStoreUsage[]
  // by name
  withoutEvents: EventStoreUsage[]
}

export function storeRows(group: Pick<EventStoreGroup, 'stores'>): StoreRows {
  return {
    withEvents: group.stores.filter(store => store.events > 0).sort((a, b) => b.bytes - a.bytes || byName(a, b)),
    // the events without a path are no path, so they are not one of the paths that have none
    withoutEvents: storesWithoutEvents(group).filter(store => store.kind !== 'none').sort(byName),
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// The list of event stores on the left

export interface StoreEntry {
  // the name of the API, or what the stores without an API hold
  label: string
  // the protocol of an API
  type?: string
  selection: ApiSelection | StoreSelection
  // one group, the jobs have one for each job
  groups: EventStoreGroup[]
  bytes: number
  events: number
  // the part of the largest entry, 0 to 1
  share: number
}

export interface StoreEntries {
  apis: StoreEntry[]
  withoutApi: StoreEntry[]
}

// The entries by size, largest first and by name if they are of the same size. Two APIs of different protocols can have the same name.
export function storeEntries(memory: SystemMemory): StoreEntries {
  const entries = new Map<string, StoreEntry>()
  for (const group of memory.eventStores.groups) {
    const selection = selectionOfGroup(group)
    const key = selectionKey(selection)
    const entry = entries.get(key) ?? {
      label: selection.kind === 'api' ? selection.name : storeLabel(selection.store),
      ...(selection.kind === 'api' ? { type: selection.type } : {}),
      selection,
      groups: [],
      bytes: 0,
      events: 0,
      share: 0,
    }
    entry.groups.push(group)
    entry.bytes += groupBytes(group)
    entry.events += groupEvents(group)
    entries.set(key, entry)
  }

  const all = [...entries.values()]
  const largest = Math.max(0, ...all.map(entry => entry.bytes))
  for (const entry of all) {
    entry.share = largest > 0 ? entry.bytes / largest : 0
  }
  const bySize = (a: StoreEntry, b: StoreEntry) => b.bytes - a.bytes || a.label.localeCompare(b.label)
  return {
    apis: all.filter(entry => entry.selection.kind === 'api').sort(bySize),
    withoutApi: all.filter(entry => entry.selection.kind === 'store').sort(bySize),
  }
}

export function findEntry(entries: StoreEntries, selection: SystemSelection): StoreEntry | undefined {
  return [...entries.apis, ...entries.withoutApi].find(entry => sameSelection(entry.selection, selection))
}

export type StoreNoun = 'path' | 'topic' | 'channel' | 'job'

// What the stores of an API are called, none for a protocol with one store (mail, LDAP). A webhook is a path here: the size applies to both.
export function apiNoun(type: string): Exclude<StoreNoun, 'job'> | undefined {
  switch (type) {
    case 'http': return 'path'
    case 'kafka':
    case 'mqtt': return 'topic'
    case 'websocket': return 'channel'
    default: return undefined
  }
}

// What the stores of an entry are called: the ones of an API, or the jobs. The other stores without an API have a single store.
export function storeNoun({ selection, type }: Pick<StoreEntry, 'selection' | 'type'>): StoreNoun | undefined {
  if (selection.kind === 'store') {
    return selection.store === 'jobs' ? 'job' : undefined
  }
  return type === undefined ? undefined : apiNoun(type)
}

// ---------------------------------------------------------------------------------------------------------------------
// The overview

export interface MemoryTotals {
  // the estimate of all event stores
  events: number
  // at least this much when all stores that have events are full, unknown without an event
  whenFull?: number
  // what the stores that have events can still grow by
  growth: number
  emptyStores: number
  // the heap without the event stores: specs, scripts, Kafka records, mails, search index. The estimate is read after the heap, so it can be above it.
  rest: number
}

export function memoryTotals(memory: SystemMemory): MemoryTotals {
  const stores = storesOf(memory.eventStores.groups)
  const events = sum(stores.map(store => store.bytes))
  const whenFull = storesWhenFull(stores)
  return {
    events,
    whenFull,
    growth: whenFull === undefined ? 0 : whenFull - events,
    emptyStores: sum(memory.eventStores.groups.map(group => storesWithoutEvents(group).length)),
    rest: Math.max(0, memory.go.heap - events),
  }
}

export type BarSegmentId = 'events' | 'rest' | 'outside' | 'free'

export interface BarSegment {
  id: BarSegmentId
  bytes: number
  // the part of the whole bar, 0 to 1
  share: number
}

export interface MemoryBar {
  segments: BarSegment[]
  // the width of the whole bar: the limit, else the usage of the container, else the Go heap
  total: number
}

// Event stores, the rest of the Go heap, outside of the Go heap (stacks, the runtime, memory of the search index) and free up to the limit.
// Without a limit the bar ends at the usage, without a container it only splits the Go heap. An estimate above the heap
// counts as the heap, so that the parts add up to the bar.
export function memoryBar(memory: SystemMemory): MemoryBar {
  const { events } = memoryTotals(memory)
  const goHeap = Math.max(memory.go.heap, events)
  const parts: { id: BarSegmentId, bytes: number }[] = [{ id: 'events', bytes: events }, { id: 'rest', bytes: goHeap - events }]

  let total = goHeap
  const { container } = memory
  if (container) {
    const outside = Math.max(0, container.usage - goHeap)
    total = Math.max(container.limit ?? 0, goHeap + outside)
    parts.push({ id: 'outside', bytes: outside })
    if (container.limit !== undefined) {
      parts.push({ id: 'free', bytes: total - goHeap - outside })
    }
  }
  return { segments: parts.map(part => ({ ...part, share: total > 0 ? part.bytes / total : 0 })), total }
}

export interface MemoryWarning {
  // what Mokapi needs in total: the usage of the container plus the growth of the event stores
  needed: number
  limit: number
  growth: number
  // the API that grows the most, none if no API can grow
  top?: { group: EventStoreGroup, growth: number, whenFull: number }
}

// The event stores don't fit into the container if its usage plus what they can still grow by is above the limit. Without a limit, a container or
// an event there is nothing to compare.
export function memoryWarning(memory: SystemMemory): MemoryWarning | undefined {
  const { container } = memory
  if (container?.limit === undefined) {
    return undefined
  }
  const { growth } = memoryTotals(memory)
  const needed = container.usage + growth
  if (needed <= container.limit) {
    return undefined
  }

  const growing = memory.eventStores.groups
    .filter(group => selectionOfGroup(group).kind === 'api')
    .map(group => {
      const whenFull = groupWhenFull(group) ?? 0
      return { group, whenFull, growth: whenFull - groupBytes(group) }
    })
    .filter(candidate => candidate.growth > 0)
    .sort((a, b) => b.growth - a.growth || byName(a.group, b.group))
  return { needed, limit: container.limit, growth, ...(growing.length > 0 ? { top: growing[0] } : {}) }
}

// ---------------------------------------------------------------------------------------------------------------------
// A new size

export interface SizeEstimate {
  whenFullNow: number
  whenFullAfter: number
}

// The size when full of the groups, now and with the new size: the size of an event times the new size for every store that has events.
// The messages of a stream have a size of their own and stay as they are. None if no store has an event.
export function estimateNewSize(groups: EventStoreGroup[], newSize: number): SizeEstimate | undefined {
  const withEvents = storesOf(groups).filter(store => store.events > 0)
  if (withEvents.length === 0) {
    return undefined
  }
  return {
    whenFullNow: sum(withEvents.map(store => storeWhenFull(store)!)),
    whenFullAfter: sum(withEvents.map(store => store.kind === 'stream' ? storeWhenFull(store)! : Math.round(store.bytes / store.events * newSize))),
  }
}

// The default size applies to every group that has no entry of its own: APIs that take the default, jobs, logs and the other stores.
export function groupsOnDefaultSize(memory: SystemMemory): EventStoreGroup[] {
  return memory.eventStores.groups.filter(group => group.sizeFrom.entry !== 'api')
}
