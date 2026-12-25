import type { RouteLocationNormalizedLoaded } from 'vue-router'

// The service frame shows a service on two sides: header, tabs and list on the left, an entry or the
// overview on the right. `sidesOf` tells which routes belong to that frame and what they show, so
// that the frame stays mounted while the user moves between them.

export type SidesRoute = Pick<RouteLocationNormalizedLoaded, 'name' | 'params' | 'hash'>

export interface Sides {
  type: ServiceType
  service: string
  // the tab of the list that is open, none if the address doesn't tell (the service shows its first tab)
  tab?: string
  // the selected path, webhook, topic, channel or mailbox, none for the overview
  entry?: string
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
  httpEndpoint: { type: 'http', tab: 'paths', param: 'endpoint' },
  httpWebhook: { type: 'http', tab: 'webhooks', param: 'webhook' },
  kafkaTopic: { type: 'kafka', tab: 'topics', param: 'topic' },
  mqttTopic: { type: 'mqtt', tab: 'topics', param: 'topic' },
  websocketChannel: { type: 'websocket', tab: 'channels', param: 'channel' },
  smtpMailbox: { type: 'mail', tab: 'mailboxes', param: 'name' },
}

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
    return { type: entryRoute.type, service, tab: entryRoute.tab, entry: entryOf(route.params[entryRoute.param]) }
  }
  const type = serviceRoutes[name]
  return type ? { type, service, tab: tabOfHash(route.hash) } : undefined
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
