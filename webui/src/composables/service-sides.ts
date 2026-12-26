import type { LocationQuery, RouteLocationNormalizedLoaded } from 'vue-router'
import { selectedLogId } from '@/composables/log-selection'

// The service frame shows a service on two sides: header, tabs and list on the left, an entry or the
// overview on the right. `sidesOf` tells which routes belong to that frame and what they show, so
// that the frame stays mounted while the user moves between them.

export type SidesRoute = Pick<RouteLocationNormalizedLoaded, 'name' | 'params' | 'hash'> & { query?: LocationQuery }

export interface Sides {
  type: ServiceType
  service: string
  // the tab of the list that is open, none if the address doesn't tell (the service shows its first tab, a list of entries)
  tab?: string
  // the selected path, webhook, topic, channel or mailbox, none for the overview
  entry?: string
  // the tab of the log that is active, none if the address shows no log: an entry without a selected row
  // shows its log inside the entry, not on the left
  logTab?: string
  // the selected row of the log in `logTab`, as `?request=<id>` or `?message=<id>` of the address
  selection?: { key: string, id: string }
}

// Where a list keeps what the user did in it while it is not mounted (the other side has all the room, or another
// tab is open): the scroll position and the entry that had the focus.
export interface ListPosition {
  scrollTop?: number
  focused?: string
}

interface EntryRoute {
  type: ServiceType
  // the tab whose list holds the entry
  tab: string
  // the route parameter that names it
  param: string
  // the tab of the log that a selection in the query of the entry activates
  logTab?: string
}

// The logs of a service by tab, with the query key of their selected row.
const logKeys: Record<ServiceType, Record<string, string>> = {
  http: { requests: 'request', webhooks: 'request', streaming: 'request' },
  kafka: { messages: 'message' },
  mqtt: { messages: 'message' },
  websocket: { messages: 'message' },
  mail: { mails: 'message' },
  ldap: { requests: 'request' },
}

const serviceRoutes: Record<string, ServiceType> = {
  httpService: 'http',
  kafkaService: 'kafka',
  mqttService: 'mqtt',
  websocketService: 'websocket',
  mailService: 'mail',
  ldapService: 'ldap',
}

const entryRoutes: Record<string, EntryRoute> = {
  httpEndpoint: { type: 'http', tab: 'paths', param: 'endpoint', logTab: 'requests' },
  httpWebhook: { type: 'http', tab: 'webhooks', param: 'webhook', logTab: 'webhooks' },
  kafkaTopic: { type: 'kafka', tab: 'topics', param: 'topic', logTab: 'messages' },
  mqttTopic: { type: 'mqtt', tab: 'topics', param: 'topic', logTab: 'messages' },
  websocketChannel: { type: 'websocket', tab: 'channels', param: 'channel', logTab: 'messages' },
  smtpMailbox: { type: 'mail', tab: 'mailboxes', param: 'name' },
}

// The tab that a service shows when the address names none: its first one. It is a list of entries, except for LDAP,
// which has no entries and starts with its log.
const startLogTab: Partial<Record<ServiceType, string>> = { ldap: 'requests' }

const httpMethods = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query']

// The endpoint of an HTTP route is the path split into segments, an operation adds its method.
// Whether a last segment that is a method name belongs to a path only the specification knows, so
// a single segment is never a method.
export function endpointMethod(endpoint: string[] | undefined): string | undefined {
  if (!endpoint || endpoint.length < 2) {
    return undefined
  }
  const last = endpoint[endpoint.length - 1]
  return httpMethods.includes(last) ? last : undefined
}

// What a route shows in the service frame, none for a route outside of it: the log of a service,
// a group, a client, a server and the full view of a request or message keep their own page.
// Demo routes carry the suffix `-demo`.
export function sidesOf(route: SidesRoute): Sides | undefined {
  const name = typeof route.name === 'string' ? route.name.replace(/-demo$/, '') : undefined
  const service = route.params.service?.toString()
  if (!name || !service) {
    return undefined
  }

  const entryRoute = entryRoutes[name]
  if (entryRoute) {
    const sides = { type: entryRoute.type, service, tab: entryRoute.tab, entry: entryOf(route.params[entryRoute.param]) }
    // a mailbox has no log, its mails open as full view
    return entryRoute.logTab ? { ...sides, ...selectionIn(route, entryRoute.type, entryRoute.logTab, false) } : sides
  }
  const type = serviceRoutes[name]
  if (!type) {
    return undefined
  }
  const tab = tabOfHash(route.hash) ?? startLogTab[type]
  return { type, service, tab, ...selectionIn(route, type, tab, true) }
}

// The tab whose log an entry shows inside of itself (the requests of a path, the messages of a topic): the frame
// tells whether it owns that log, none for an entry without a log and for the routes of a service.
export function logTabOfEntry(route: SidesRoute): string | undefined {
  const name = typeof route.name === 'string' ? route.name.replace(/-demo$/, '') : undefined
  return name ? entryRoutes[name]?.logTab : undefined
}

// The log that is active and its selected row. On a tab without a log a selection is ignored. A log tab of the
// service is active without a selection, the log of an entry only with one.
function selectionIn(route: SidesRoute, type: ServiceType, tab: string | undefined, activeWithoutSelection: boolean) {
  const key = tab ? logKeys[type][tab] : undefined
  if (!tab || !key) {
    return {}
  }
  const id = route.query ? selectedLogId(route.query, key) : undefined
  if (id) {
    return { logTab: tab, selection: { key, id } }
  }
  return activeWithoutSelection ? { logTab: tab } : {}
}

// The sub tabs of an entry use the hash too, which is why an entry takes its tab from the route.
function tabOfHash(hash: string): string | undefined {
  const prefix = '#tab-'
  return hash.startsWith(prefix) && hash.length > prefix.length ? hash.slice(prefix.length) : undefined
}

// The segments of a path are an array. A path and each of its methods are one entry.
function entryOf(param: string | string[] | undefined): string | undefined {
  const segments = typeof param === 'string' ? [param] : param ?? []
  const path = endpointMethod(segments) ? segments.slice(0, -1) : segments
  return path.length > 0 ? path.join('/') : undefined
}
