import dayjs from 'dayjs'
import { configLabel } from '@/composables/breadcrumb'
import { failedStatusTone, rowFailure, type Tone } from '@/composables/event-failure'
import { requestTarget } from '@/composables/http-request-row'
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
}

// A chain matches if any of its events matches, it always stays whole.
export interface TimelineFilter {
    // any event of the chain failed
    onlyFailed: boolean
    // the chain has effects, not only a root
    withEffects: boolean
    // any event belongs to one of them, empty shows all protocols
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
        return { root: rootRow, effects }
    })
}

// The root and its effects in the order they are shown.
export function chainEvents(chain: TimelineChain): TimelineRow[] {
    return [chain.root, ...chain.effects]
}

// The first failed event in the order shown (depth first), not the earliest by time.
export function firstFailed(chain: TimelineChain): TimelineRow | undefined {
    return chainEvents(chain).find(row => row.event.failure)
}

// The event whose details a click on the chain shows: the first failed one, else the root.
export function defaultEvent(chain: TimelineChain): TimelineRow {
    return firstFailed(chain) ?? chain.root
}

// What a root says whose cause is not among the loaded events.
export const missingCauseNote = 'caused by an event that is no longer kept'

// The failure that a list shows for a chain: the first failed event, and where it failed if that is an effect
// and not the root (the label of its protocol).
export function chainFailure(chain: TimelineChain): { failure: EventFailure, failedIn?: string } | undefined {
    const failed = firstFailed(chain)
    return failed && { failure: rowFailure(failed.event)!, failedIn: failed === chain.root ? undefined : failed.label }
}

// The chain that has the event, a root or an effect.
export function chainOf(chains: TimelineChain[], eventId: string): TimelineChain | undefined {
    return chains.find(chain => chainEvents(chain).some(row => row.event.id === eventId))
}

// The effects of a chain by protocol in the order they first appear, e.g. `Kafka 2, Mail, MQTT`. A request
// of a script (`HTTP→`) is not told apart from the others by its protocol but stays apart from `HTTP`.
export function effectsByProtocol(chain: TimelineChain): string {
    const counts = new Map<string, number>()
    for (const { label } of chain.effects) {
        counts.set(label, (counts.get(label) ?? 0) + 1)
    }
    return [...counts].map(([label, count]) => count > 1 ? `${label} ${count}` : label).join(', ')
}

// The line below a chain in a list when nothing failed with a reason: the missing cause, the effects by protocol,
// the service. A job without effects has no service.
export function chainDetail(chain: TimelineChain): string | undefined {
    if (chain.root.missingCause) {
        return missingCauseNote
    }
    return chain.effects.length > 0 ? `→ ${effectsByProtocol(chain)}` : chain.root.service
}

function matches(chain: TimelineChain, filter: TimelineFilter): boolean {
    return (!filter.onlyFailed || !!firstFailed(chain)) &&
        (!filter.withEffects || chain.effects.length > 0) &&
        (filter.protocols.length === 0 || chainEvents(chain).some(row => filter.protocols.includes(row.protocol)))
}

export function filterChains(chains: TimelineChain[], filter: TimelineFilter): TimelineChain[] {
    return chains.filter(chain => matches(chain, filter))
}

// The number of **Only failed**: the failed chains among those that the other filters leave.
export function countFailedChains(chains: TimelineChain[], filter: TimelineFilter): number {
    return filterChains(chains, { ...filter, onlyFailed: true }).length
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

// What the output of a script says about the event of an entry: the label of its protocol, title, status and the full view it links to
// (none for a rejected mail). The status has the color the logs give it.
export interface OutputEvent extends Pick<TimelineRow, 'label' | 'title' | 'method' | 'target' | 'status'> {
    view?: ReturnType<typeof fullViewOf>
    tone?: Tone
    // of an HTTP request: the whole URL, which `target` shortens like the request log does
    url?: string
}

// Like `describeEvent`, but a request of a mock shows path and query as they were sent and not the path of its operation: that is what
// the user did and what the script saw. The timeline keeps the path, it groups requests by their operation.
export function outputEventOf(event: ServiceEvent): OutputEvent {
    const { label, title, method, target, status } = describeEvent(event)
    const shown = { label, title, method, target, status, view: fullViewOf(event), tone: failedStatusTone(event.failure) }
    if (event.traits.namespace !== 'http') {
        return shown
    }
    const { request } = event.data as HttpEventData
    const { path, query } = requestTarget(request.url)
    return { ...shown, ...requestTitle(request.method, path + query), url: request.url }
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
        return data.error ? { text: 'Error' } : undefined
    }
    return { text: `${data.response.statusCode}` }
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
    return error ? { text: 'Rejected' } : undefined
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
        status: status ? { text: status } : undefined,
    }
}

function mailRow(event: ServiceEvent): RowParts {
    const data = event.data as SmtpEventData
    const rejected = mailStatus(data) === 'Rejected'
    return {
        // a mail rejected before its content has neither
        title: data.subject || data.from || '(no subject)',
        status: { text: rejected ? 'Rejected' : 'Accepted' },
    }
}

// `5s` is a run every 5 seconds, a cron expression is shown as it is.
const interval = /^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/

function jobRow(event: ServiceEvent): RowParts {
    const data = event.data as JobExecution
    const schedule = interval.test(data.schedule) ? `every ${data.schedule}` : data.schedule
    return {
        title: `${data.tags.name} (${schedule})`,
        status: { text: jobStatus(data) },
    }
}
