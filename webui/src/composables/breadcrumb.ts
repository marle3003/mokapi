// composables/breadcrumb.ts
import { type InjectionKey, type Ref, inject, provide, ref, watchEffect, onUnmounted } from 'vue'
import type { RouteLocationNormalizedLoaded, RouteLocationRaw } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { formatScriptName, isPlaygroundScript } from '@/composables/playground-script'

const key: InjectionKey<Ref<BreadcrumbItem[]>> = Symbol('breadcrumb-tail')

/** Im Layout: stellt den Platz für den variablen Teil bereit */
export function provideBreadcrumb() {
  const tail = ref<BreadcrumbItem[]>([])
  provide(key, tail)
  return tail
}

/** In der Unterseite: setzt den variablen Teil */
export function useBreadcrumb(items: () => BreadcrumbItem[]) {
  const tail = inject(key)
  if (!tail) return
  watchEffect(() => { tail.value = items() })
  onUnmounted(() => { tail.value = [] })
}

type BreadcrumbRoute = Pick<RouteLocationNormalizedLoaded, 'name' | 'params'>

const protocolText: Record<ServiceType, string> = {
  http: 'HTTP', kafka: 'Kafka', mqtt: 'MQTT', websocket: 'Websocket', mail: 'Mail', ldap: 'LDAP',
}

const logLabels: Record<ServiceType, string> = {
  http: 'Requests', ldap: 'Requests', kafka: 'Messages', mqtt: 'Messages', websocket: 'Messages', mail: 'Mails',
}

/** Resources of an event that sit between the service and the event: Kafka/MQTT topic, Websocket channel */
const eventResources: Partial<Record<ServiceType, { trait: string, route: string, param: string }>> = {
  kafka: { trait: 'topic', route: 'kafkaTopic', param: 'topic' },
  mqtt: { trait: 'topic', route: 'mqttTopic', param: 'topic' },
  websocket: { trait: 'channel', route: 'websocketChannel', param: 'channel' },
}

export function logLabel(type: ServiceType): string {
  return logLabels[type]
}

export function protocolBreadcrumb(type: ServiceType): BreadcrumbItem {
  return { text: protocolText[type], to: { name: getRouteName(type).value } }
}

export function serviceRoute(type: ServiceType, serviceName: string) {
  return { name: getRouteName(`${type}Service`).value, params: { service: serviceName } }
}

export function httpServiceRoute(serviceName: string) {
  return serviceRoute('http', serviceName)
}

export function httpPathRoute(serviceName: string, path: string): RouteLocationRaw {
  return {
    name: getRouteName('httpEndpoint').value,
    params: { service: serviceName, endpoint: path.substring(1).split('/') },
  }
}

export function httpWebhookRoute(serviceName: string, webhook: string, method: string): RouteLocationRaw {
  return {
    name: getRouteName('httpWebhook').value,
    params: { service: serviceName, webhook, method: method.toLowerCase() },
  }
}

export function httpWebhooksRoute(serviceName: string): RouteLocationRaw {
  return { ...serviceRoute('http', serviceName), hash: '#tab-webhooks' }
}

export function httpOperationRoute(serviceName: string, path: string, method: string): RouteLocationRaw {
  return {
    name: getRouteName('httpEndpoint').value,
    params: { service: serviceName, endpoint: [...path.substring(1).split('/'), method.toLowerCase()] },
  }
}

/** The operation a request was matched to, from the traits of its event; none for a request that matched no operation */
export function httpEventOperationRoute(traits: Record<string, string>): RouteLocationRaw | undefined {
  const { name, path, method } = traits
  return name && path && method ? httpOperationRoute(name, path, method) : undefined
}

/** Base of a service view: protocol, service and, on the service log, the log label */
export function serviceBreadcrumb(type: ServiceType, serviceName: string | undefined, route: BreadcrumbRoute): BreadcrumbItem[] {
  const base = [protocolBreadcrumb(type)]
  if (!serviceName) return base

  if (route.name === getRouteName(`${type}Service`).value) {
    return [...base, { text: serviceName }]
  }
  base.push({ text: serviceName, to: serviceRoute(type, serviceName) })
  if (route.name === getRouteName(`${type}ServiceLog`).value) {
    base.push({ text: logLabel(type) })
  }
  if (type === 'http' && route.name === getRouteName('httpServiceStreams').value) {
    base.push({ text: 'Streaming' })
  }
  return base
}

const serviceTypes = Object.keys(protocolText) as ServiceType[]

/**
 * Base of the views that DashboardViews renders outside a service view: protocol logs, Job and Config.
 * Job and Config add their tail themselves.
 */
export function outsideServiceBreadcrumb(route: Pick<RouteLocationNormalizedLoaded, 'name'>): BreadcrumbItem[] {
  const type = serviceTypes.find(t => route.name === getRouteName(`${t}Log`).value)
  if (type) {
    return [protocolBreadcrumb(type), { text: logLabel(type) }]
  }
  if (route.name === getRouteName('job').value) {
    return [{ text: 'Jobs', to: { name: getRouteName('jobs').value } }]
  }
  if (route.name === getRouteName('config').value) {
    return [{ text: 'Configs', to: { name: getRouteName('configs').value } }]
  }
  return []
}

/** The file name of a config URL, the full URL when it has none, `playground:/orders.ts` for a playground script */
export function configLabel(url: string): string {
  if (isPlaygroundScript(url)) {
    return formatScriptName(url)
  }
  return url.split(/[?#]/)[0].split('/').pop() || url
}

/**
 * Tail of an event detail page, built from the traits only. Levels without trait data are left out.
 * A route with a :service param is inside a service view that already shows the service.
 * `resourceMissing`: the topic the event names doesn't exist, it is shown without a link.
 */
export function eventBreadcrumb(type: ServiceType, traits: Traits, route: BreadcrumbRoute, lastLabel: string, resourceMissing = false): BreadcrumbItem[] {
  const hasServiceInBase = !!route.params.service
  const service = hasServiceInBase ? route.params.service.toString() : traits.name
  const tail: BreadcrumbItem[] = []

  if (service && !hasServiceInBase) {
    tail.push({ text: service, to: serviceRoute(type, service) })
  }
  if (service) {
    const resources = resourceBreadcrumbs(type, service, traits)
    tail.push(...resourceMissing ? resources.map(({ text }) => ({ text })) : resources)
  }
  return [...tail, { text: lastLabel }]
}

function resourceBreadcrumbs(type: ServiceType, service: string, traits: Traits): BreadcrumbItem[] {
  if (type === 'http') {
    return httpResourceBreadcrumbs(service, traits)
  }
  const resource = eventResources[type]
  const name = resource && traits[resource.trait]
  if (!resource || !name) return []
  return [{ text: name, to: { name: getRouteName(resource.route).value, params: { service, [resource.param]: name } } }]
}

function httpResourceBreadcrumbs(service: string, traits: Traits): BreadcrumbItem[] {
  const { path, method, webhook } = traits
  if (webhook) return httpWebhookBreadcrumbs(service, webhook, method)
  if (!path) return []
  const items: BreadcrumbItem[] = [{ text: path, to: httpPathRoute(service, path) }]
  if (method) {
    items.push({ text: method.toUpperCase(), to: httpOperationRoute(service, path, method) })
  }
  return items
}

function httpWebhookBreadcrumbs(service: string, webhook: string, method: string | undefined): BreadcrumbItem[] {
  if (!method) return [{ text: 'Webhooks', to: httpWebhooksRoute(service) }, { text: webhook }]
  const to = httpWebhookRoute(service, webhook, method)
  return [
    { text: 'Webhooks', to: httpWebhooksRoute(service) },
    { text: webhook, to },
    { text: method.toUpperCase(), to },
  ]
}
