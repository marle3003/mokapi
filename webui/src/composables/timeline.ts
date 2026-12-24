import dayjs from 'dayjs'
import { configLabel } from '@/composables/breadcrumb'
import { formatScriptName, isPlaygroundScript } from '@/composables/playground-script'
import { jobStatus } from '@/composables/job'
import { ldapHeadText } from '@/composables/ldap'
import { mailStatus } from '@/composables/mail'
import { rawValue } from '@/composables/message-value'
import { useMqtt } from '@/composables/mqtt'

export type TimelineProtocol = 'http' | 'kafka' | 'mqtt' | 'websocket' | 'ldap' | 'mail' | 'job'

// The protocols the filter offers. The job namespace is shown as Jobs.
export const timelineProtocols: { id: TimelineProtocol, label: string }[] = [
    { id: 'http', label: 'HTTP' },
    { id: 'kafka', label: 'Kafka' },
    { id: 'mqtt', label: 'MQTT' },
    { id: 'websocket', label: 'WebSocket' },
    { id: 'ldap', label: 'LDAP' },
    { id: 'mail', label: 'Mail' },
    { id: 'job', label: 'Jobs' },
]

export interface TimelineStatus {
    text: string
    tone: 'success' | 'warning' | 'error'
}

// A line of the timeline: a root or one of its effects.
export interface TimelineRow {
    event: ServiceEvent
    protocol: TimelineProtocol
    // short protocol name of the row, `HTTP→` for a request that a script sends
    label: string
    title: string
    // of an HTTP request: its method, which `title` shows in front of `target`
    method?: string
    // the URL or path of an HTTP request, the topic of a Kafka message: `title` without method and key
    target?: string
    status?: TimelineStatus
    // the script the event came from: the id of its config, see `scriptLabel`
    script?: string
    // name of the service (API, cluster, ...), jobs and requests of a script have none
    service?: string
    // 0 for a root, 1 for its direct effects
    depth: number
    // `+4 ms`, the time after the root; a root has none
    offset?: string
    // a root whose cause is not kept anymore
    missingCause: boolean
}

// A root with all its effects (any depth), in the order they are shown.
export interface TimelineChain {
    root: TimelineRow
    effects: TimelineRow[]
    // the root and its effects
    count: number
}

export interface TimelineFilter {
    onlyChains: boolean
    // empty shows all protocols
    protocols: TimelineProtocol[]
}

const namespaces: TimelineProtocol[] = timelineProtocols.map(p => p.id)

export function eventProtocol(event: ServiceEvent): TimelineProtocol | undefined {
    return namespaces.find(id => id === event.traits.namespace)
}

// Log lines of a store (`log`) and the single messages of an HTTP stream belong to no chain.
function isTimelineEvent(event: ServiceEvent): boolean {
    return eventProtocol(event) !== undefined && !['log', 'stream-message'].includes(event.traits.type)
}

// `+4 ms` below one second, `+2.0 s` above. A clock that runs backwards shows `+0 ms`.
export function formatOffset(ms: number): string {
    const rounded = Math.max(0, Math.round(ms))
    return rounded < 1000 ? `+${rounded} ms` : `+${(rounded / 1000).toFixed(1)} s`
}

// Roots newest first, below each root its effects as a tree in the order they happened. An event
// whose cause is not in `events` is a root as well.
export function buildTimeline(events: ServiceEvent[]): TimelineChain[] {
    // the API lists newest first, so of two events with the same time the later one in the list is older
    const kept = events.filter(isTimelineEvent).map((event, index) => ({ event, index, at: Date.parse(event.time) }))
    const byId = new Map(kept.map(item => [item.event.id, item]))

    const effectsOf = new Map<string, typeof kept>()
    const roots: typeof kept = []
    for (const item of kept) {
        const cause = item.event.causedBy
        if (cause && byId.has(cause)) {
            effectsOf.set(cause, [...(effectsOf.get(cause) ?? []), item])
        } else {
            roots.push(item)
        }
    }

    const oldestFirst = (a: typeof kept[number], b: typeof kept[number]) => a.at - b.at || b.index - a.index
    const newestFirst = (a: typeof kept[number], b: typeof kept[number]) => b.at - a.at || a.index - b.index

    return roots.sort(newestFirst).map(root => {
        const rootRow = toRow(root.event, 0, undefined, !!root.event.causedBy)
        const effects: TimelineRow[] = []
        const walk = (id: string, depth: number) => {
            for (const effect of (effectsOf.get(id) ?? []).sort(oldestFirst)) {
                effects.push(toRow(effect.event, depth, formatOffset(effect.at - root.at), false))
                walk(effect.event.id, depth + 1)
            }
        }
        walk(root.event.id, 1)
        return { root: rootRow, effects, count: 1 + effects.length }
    })
}

export function filterChains(chains: TimelineChain[], filter: TimelineFilter): TimelineChain[] {
    return chains.filter(chain =>
        (!filter.onlyChains || chain.effects.length > 0) &&
        (filter.protocols.length === 0 || filter.protocols.includes(chain.root.protocol)))
}

// The roots of a page (1-based).
export function pageOfChains(chains: TimelineChain[], page: number, size: number): TimelineChain[] {
    return chains.slice((page - 1) * size, page * size)
}

// Which existing detail panel shows an event.
export type PanelKind =
    | 'http' | 'kafka-message' | 'kafka-request' | 'mqtt-message' | 'mqtt-request'
    | 'websocket-message' | 'websocket-event' | 'ldap' | 'mail' | 'job'

export function panelKind(event: ServiceEvent): PanelKind {
    const isRequest = event.traits.type === 'request'
    switch (event.traits.namespace) {
        case 'kafka': return isRequest ? 'kafka-request' : 'kafka-message'
        case 'mqtt': return isRequest ? 'mqtt-request' : 'mqtt-message'
        case 'websocket': return event.traits.type === 'message' ? 'websocket-message' : 'websocket-event'
        case 'http': return 'http'
        default: return event.traits.namespace as 'ldap' | 'mail' | 'job'
    }
}

// The time of a root, to the millisecond: effects are told apart by their offset to it.
export function formatTime(time: string): string {
    return dayjs(time).format('YYYY-MM-DD HH:mm:ss.SSS')
}

// The route name (as `getRouteName` takes it) and params of the full view of an event. A rejected mail
// has no mail to show.
export function fullViewOf(event: ServiceEvent): { route: string, params: Record<string, string> } | undefined {
    const { id, traits } = event
    switch (panelKind(event)) {
        case 'http': return { route: 'httpRequest', params: { id } }
        case 'kafka-message': return { route: 'kafkaMessage', params: { id } }
        case 'kafka-request': return { route: 'kafkaRequest', params: { service: traits.name, id } }
        case 'mqtt-message': return { route: 'mqttMessage', params: { id } }
        case 'mqtt-request': return { route: 'mqttRequest', params: { service: traits.name, id } }
        case 'websocket-message': return { route: 'websocketMessage', params: { id } }
        case 'websocket-event': return { route: 'websocketEvent', params: { service: traits.name, id } }
        case 'ldap': return { route: 'ldapRequest', params: { id } }
        case 'job': return { route: 'job', params: { id } }
        case 'mail': {
            const data = event.data as SmtpEventData
            return mailStatus(data) === 'Rejected' ? undefined : { route: 'smtpMail', params: { id: data.messageId } }
        }
    }
}

// What a single event is about, without the place it has in a chain.
export function describeEvent(event: ServiceEvent): TimelineRow {
    return toRow(event, 0, undefined, false)
}

function toRow(event: ServiceEvent, depth: number, offset: string | undefined, missingCause: boolean): TimelineRow {
    const protocol = eventProtocol(event)!
    const row = { event, protocol, depth, offset, missingCause, status: undefined, script: undefined, service: event.traits.name as string | undefined }
    const label = timelineProtocols.find(p => p.id === protocol)!.label
    switch (protocol) {
        case 'http': return { ...row, ...httpRow(event, label) }
        case 'kafka': return { ...row, label, ...kafkaRow(event) }
        case 'mqtt': return { ...row, label, ...mqttRow(event) }
        case 'websocket': return { ...row, label, ...websocketRow(event) }
        case 'ldap': return { ...row, label, ...ldapRow(event) }
        case 'mail': return { ...row, label, ...mailRow(event) }
        case 'job': return { ...row, label: 'Job', service: undefined, ...jobRow(event) }
    }
}

type RowParts = Pick<TimelineRow, 'title'> & Partial<Pick<TimelineRow, 'method' | 'target' | 'status' | 'script' | 'label' | 'service'>>

// The script of an event is the id of its config (a script request of the HTTP client has its file name).
// The file name of the config, else the last segment of what the event has, which is all there is
// until the configs are loaded.
export function scriptLabel(script: string | undefined, configs: Config[]): string | undefined {
    const config = configs.find(c => c.id === script)
    if (config) {
        return configLabel(config.url)
    }
    return script && isPlaygroundScript(script) ? formatScriptName(script) : script?.split(/[\\/]/).pop()
}

function httpRow(event: ServiceEvent, label: string): RowParts & { label: string } {
    const data = event.data as HttpEventData
    const isClient = event.traits.type === 'client'
    const isWebhook = !!event.traits.webhook
    const status = httpStatus(data)
    if (isClient || isWebhook) {
        return {
            label: `${label}→`,
            ...requestTitle(data.request.method, data.request.url),
            status,
            script: isClient ? event.traits.name : data.script,
            service: isClient ? undefined : event.traits.name,
        }
    }
    // a request that matches no endpoint has no path in its traits
    const title = event.traits.path
        ? requestTitle(event.traits.method, event.traits.path)
        : requestTitle(data.request.method, data.request.url)
    return { label, ...title, status }
}

function requestTitle(method: string, target: string) {
    return { method, target, title: `${method} ${target}` }
}

function httpStatus(data: HttpEventData): TimelineStatus | undefined {
    if (!data.response) {
        return data.error ? { text: 'Error', tone: 'error' } : undefined
    }
    const code = data.response.statusCode
    return { text: `${code}`, tone: code >= 500 ? 'error' : code >= 400 ? 'warning' : 'success' }
}

function kafkaRow(event: ServiceEvent): RowParts {
    if (event.traits.type === 'request') {
        return { title: (event.data as KafkaRequestLog).header.requestName }
    }
    const data = event.data as KafkaMessageData
    const key = kafkaKey(data)
    return {
        title: key ? `${data.topic} key ${key}` : data.topic,
        target: data.topic,
        script: data.script,
        status: rejectedStatus(data.error),
    }
}

// A rejected message has its key only in `binary`.
export function kafkaKey(data: KafkaMessageData): string | undefined {
    return (data.error ? rawValue(data.key ?? {}) : data.key?.value) || undefined
}

// A rejected message was not delivered; an accepted one has no status.
function rejectedStatus(error: string | undefined): TimelineStatus | undefined {
    return error ? { text: 'Rejected', tone: 'error' } : undefined
}

function mqttRow(event: ServiceEvent): RowParts {
    if (event.traits.type === 'request') {
        return { title: useMqtt().formatType((event.data as MqttRequestLog).type) }
    }
    const data = event.data as MqttMessageData
    return {
        title: data.topic,
        script: data.script,
        status: rejectedStatus(data.error),
    }
}

function websocketRow(event: ServiceEvent): RowParts {
    if (event.traits.type === 'message') {
        const data = event.data as WebsocketMessageData
        return { title: `${data.direction} ${data.channel}`, script: data.script }
    }
    const data = event.data as WebsocketConnectionLog
    return { title: `${data.type} ${data.channel}` }
}

function ldapRow(event: ServiceEvent): RowParts {
    const data = event.data as LdapEventData
    const head = ldapHeadText(data.request)
    const status = data.response?.status
    return {
        title: head ? `${data.request.operation} ${head}` : data.request.operation,
        status: status ? { text: status, tone: status === 'Success' ? 'success' : 'error' } : undefined,
    }
}

function mailRow(event: ServiceEvent): RowParts {
    const data = event.data as SmtpEventData
    const rejected = mailStatus(data) === 'Rejected'
    return {
        // a mail rejected before its content has neither
        title: data.subject || data.from || '(no subject)',
        status: { text: rejected ? 'Rejected' : 'Accepted', tone: rejected ? 'error' : 'success' },
    }
}

// `5s` is a run every 5 seconds, a cron expression is shown as it is.
const interval = /^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/

function jobRow(event: ServiceEvent): RowParts {
    const data = event.data as JobExecution
    const status = jobStatus(data)
    const schedule = interval.test(data.schedule) ? `every ${data.schedule}` : data.schedule
    return {
        title: `${data.tags.name} (${schedule})`,
        status: { text: status, tone: status === 'Error' ? 'error' : status === 'Warning' ? 'warning' : 'success' },
    }
}
