import { endpointMethod } from '@/composables/service-sides'
import { systemLabel, systemSidesOf } from '@/composables/system-sides'

type Params = Record<string, unknown>

// Pages that show the same for every visit, or whose id would not tell the reader anything.
const pageLabels: Record<string, string> = {
    dashboard: 'Overview',
    serviceList: 'Services',
    search: 'Search',
    http: 'HTTP',
    kafka: 'Kafka',
    ldap: 'LDAP',
    mail: 'Mail',
    mqtt: 'MQTT',
    websocket: 'Websocket',
    jobs: 'Jobs',
    job: 'Job',
    configs: 'Configs',
    config: 'Config',
    faker: 'Faker',
    playground: 'Playground',
    timeline: 'Timeline',
    httpLog: 'Requests',
    ldapLog: 'Requests',
    mailLog: 'Mails',
    kafkaLog: 'Messages',
    httpRequest: 'HTTP Request',
    kafkaRequest: 'Kafka Request',
    kafkaMessage: 'Kafka Message',
    ldapRequest: 'LDAP Request',
    smtpMail: 'Mail',
    mqttLog: 'Messages',
    mqttRequest: 'MQTT Request',
    mqttMessage: 'MQTT Message',
    websocketLog: 'Messages',
    websocketMessage: 'Websocket Message',
    websocketEvent: 'Websocket Event',
}

// Pages that are named after one of their route params.
const nameParams: Record<string, string> = {
    httpService: 'service',
    httpWebhook: 'webhook',
    kafkaService: 'service',
    kafkaServer: 'server',
    kafkaTopic: 'topic',
    kafkaGroup: 'group',
    kafkaGroupMember: 'member',
    kafkaClient: 'clientId',
    ldapService: 'service',
    mailService: 'service',
    smtpMailbox: 'name',
    mqttService: 'service',
    mqttServer: 'server',
    mqttTopic: 'topic',
    mqttClient: 'clientId',
    websocketService: 'service',
    websocketServer: 'server',
    websocketChannel: 'channel',
    websocketClient: 'id',
    playgroundScript: 'name',
}

// The website demo dashboard has the same routes with a `-demo` suffix.
function liveRouteName(routeName: string | symbol | undefined | null): string | undefined {
    return typeof routeName === 'string' ? routeName.replace(/-demo$/, '') : undefined
}

// Short name of a dashboard page for tabs and pinned entries; the full title is their tooltip.
// Undefined when the route is not a dashboard page.
export function routeLabel(routeName: string | symbol | undefined | null, params: Params): string | undefined {
    const name = liveRouteName(routeName)
    if (name === undefined) {
        return undefined
    }
    if (name === 'httpEndpoint') {
        return endpointPath(params.endpoint as string[] | undefined)
    }
    if (name === 'httpServiceLog' || name === 'ldapServiceLog') {
        return `${params.service} requests`
    }
    if (name === 'httpServiceStreams') {
        return `${params.service} streams`
    }
    if (name === 'kafkaServiceLog' || name === 'mqttServiceLog' || name === 'websocketServiceLog') {
        return `${params.service} messages`
    }
    if (name === 'mailServiceLog') {
        return `${params.service} mails`
    }
    const system = systemSidesOf({ name, params })
    if (system) {
        return systemLabel(system)
    }
    const nameParam = nameParams[name]
    return nameParam ? (params[nameParam] as string | undefined) : pageLabels[name]
}

// Method of the operation a page shows, for the badge next to the label. Undefined for every other page.
export function routeMethod(routeName: string | symbol | undefined | null, params: Params): string | undefined {
    switch (liveRouteName(routeName)) {
        case 'httpEndpoint':
            return endpointMethod(params.endpoint as string[] | undefined)
        case 'httpWebhook':
            return params.method as string | undefined
        default:
            return undefined
    }
}

// The operation's method is shown as a badge next to the label, not in it.
function endpointPath(endpoint: string[] | undefined): string {
    const segments = endpoint ?? []
    return '/' + (endpointMethod(segments) ? segments.slice(0, -1) : segments).join('/')
}
