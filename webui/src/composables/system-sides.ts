import type { LocationQuery, RouteLocationNamedRaw } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'

// The System view shows its list of event stores on the left and the overview, a store or the startup values on the right.
// `systemSidesOf` tells what the address asks for, the functions below build the addresses. All of them are one view
// (`viewKey`), so the list, the scroll position and an entered size stay while the user moves between them.
//
//   /dashboard/system                              Memory: overview
//   /dashboard/system/stores/<type>/<name>         Memory: an API, type and name because two protocols can share a name
//   /dashboard/system/stores/default, logs, jobs,
//     http-client, other                           Memory: the default size, and stores without an API
//   /dashboard/system/startup                      Startup
//
// An API has two segments and a store without an API one, so an API named `default` or `logs` can't collide with them.
// The segments are encoded as a path, a `/` in the name is `%2F`.

export const fixedStores = ['default', 'logs', 'jobs', 'http-client', 'other'] as const

export type FixedStore = typeof fixedStores[number]

const storeLabels: Record<FixedStore, string> = {
  default: 'Default size',
  logs: 'Logs',
  jobs: 'Jobs',
  'http-client': 'Outgoing HTTP requests',
  other: 'Events without an API',
}

export type SystemTab = 'memory' | 'startup'

// an API of a protocol, it may be missing in the data
export type ApiSelection = { kind: 'api', type: string, name: string }
// the default size and the stores that no API owns
export type StoreSelection = { kind: 'store', store: FixedStore }

export type SystemSelection =
  | { kind: 'overview' }
  | ApiSelection
  | StoreSelection
  // an address under /stores that names nothing
  | { kind: 'unknown' }

export interface SystemSides {
  tab: SystemTab
  selection: SystemSelection
}

const memoryRoute = 'system'
const startupRoute = 'systemStartup'
const storesRoute = 'systemStores'

function liveName(name: unknown): string | undefined {
  return typeof name === 'string' ? name.replace(/-demo$/, '') : undefined
}

// Whether the route is a page of the System view, which is one view for all of them.
export function isSystemRoute(name: unknown): boolean {
  const live = liveName(name)
  return live === memoryRoute || live === startupRoute || live === storesRoute
}

// What a route shows in the System view, none for another route.
export function systemSidesOf(route: { name: unknown, params: Record<string, unknown> }): SystemSides | undefined {
  switch (liveName(route.name)) {
    case memoryRoute:
      return { tab: 'memory', selection: { kind: 'overview' } }
    case startupRoute:
      return { tab: 'startup', selection: { kind: 'overview' } }
    case storesRoute:
      return { tab: 'memory', selection: storeSelection(segmentsOf(route.params.store)) }
    default:
      return undefined
  }
}

function segmentsOf(param: unknown): string[] {
  return Array.isArray(param) ? param.map(String) : typeof param === 'string' ? [param] : []
}

function storeSelection(segments: string[]): SystemSelection {
  const [first, second] = segments
  if (segments.length === 1 && isFixedStore(first)) {
    return { kind: 'store', store: first }
  }
  if (segments.length === 2 && first && second) {
    return { kind: 'api', type: first, name: second }
  }
  return { kind: 'unknown' }
}

function isFixedStore(value: string): value is FixedStore {
  return (fixedStores as readonly string[]).includes(value)
}

// The name of the page for tabs, pins and the title of the window.
export function systemLabel({ tab, selection }: SystemSides): string {
  if (tab === 'startup') {
    return 'System: Startup'
  }
  switch (selection.kind) {
    case 'api':
      return `System: ${selection.name}`
    case 'store':
      return `System: ${storeLabels[selection.store]}`
    default:
      return 'System'
  }
}

// A link keeps the other query parameters, the refresh interval of the dashboard.
function link(name: string, query: LocationQuery, store?: string[]): RouteLocationNamedRaw {
  return { name: getRouteName(name).value, ...(store ? { params: { store } } : {}), query }
}

export function systemOverviewLink(query: LocationQuery): RouteLocationNamedRaw {
  return link(memoryRoute, query)
}

export function systemStartupLink(query: LocationQuery): RouteLocationNamedRaw {
  return link(startupRoute, query)
}

export function systemApiLink(type: string, name: string, query: LocationQuery): RouteLocationNamedRaw {
  return link(storesRoute, query, [type, name])
}

export function storeLink(store: FixedStore, query: LocationQuery): RouteLocationNamedRaw {
  return link(storesRoute, query, [store])
}

const storesWithoutApi: Record<string, FixedStore> = { job: 'jobs', log: 'logs', httpClient: 'http-client', other: 'other' }

// What a group of the event stores selects: its API, or the stores without an API of its type (all jobs are one).
export function selectionOfGroup(group: { type: string, name?: string }): ApiSelection | StoreSelection {
  const store = storesWithoutApi[group.type]
  return store ? { kind: 'store', store } : { kind: 'api', type: group.type, name: group.name ?? '' }
}

// What an entry of the list can lead to: the overview, an API or stores without an API.
export function selectionLink(selection: ApiSelection | StoreSelection | { kind: 'overview' }, query: LocationQuery): RouteLocationNamedRaw {
  switch (selection.kind) {
    case 'overview':
      return systemOverviewLink(query)
    case 'api':
      return systemApiLink(selection.type, selection.name, query)
    case 'store':
      return storeLink(selection.store, query)
  }
}

// The key of an entry of the list (`data-entry`): the type and the name, because two APIs can have the same name. An API
// has a slash and the others none, so none of them can take the key of another.
export function selectionKey(selection: SystemSelection): string {
  switch (selection.kind) {
    case 'api':
      return `${selection.type}/${selection.name}`
    case 'store':
      return selection.store
    default:
      return selection.kind
  }
}

export function storeLabel(store: FixedStore): string {
  return storeLabels[store]
}

// Whether two addresses select the same API or the same stores.
export function sameSelection(a: SystemSelection, b: SystemSelection): boolean {
  if (a.kind === 'api' && b.kind === 'api') {
    return a.type === b.type && a.name === b.name
  }
  if (a.kind === 'store' && b.kind === 'store') {
    return a.store === b.store
  }
  return a.kind === b.kind
}
