import dayjs from 'dayjs'
import { rawValue } from '@/composables/message-value'
import { latestTimestamp, protocolMetrics, sumServiceMetric } from '@/composables/protocol-metrics'
import { describeEvent, kafkaKey, panelKind, type TimelineProtocol } from '@/composables/timeline'

// the rows of the problems table before "Show all"
export const visibleProblems = 5

// Equal problems: the events that failed with the same status and reason at the same place.
export interface Problem {
    key: string
    protocol: TimelineProtocol
    // short name of the protocol, for a row without a method badge
    label: string
    method?: string
    title: string
    // jobs have their name, requests without an endpoint and requests of a script have none
    service?: string
    status: string
    reason: string
    // a 4xx is a mistake of the client, everything else is an error
    tone: 'warning' | 'error'
    // newest first
    events: ServiceEvent[]
}

// The rows of the failed events, the one with the latest event first.
export function groupProblems(events: ServiceEvent[]): Problem[] {
    const newestFirst = [...events].sort((a, b) => Date.parse(b.time) - Date.parse(a.time))
    const problems = new Map<string, Problem>()

    for (const event of newestFirst) {
        const failure = event.failure
        if (!failure) {
            continue
        }
        const row = describeEvent(event)
        const service = row.protocol === 'job' ? event.traits.name : row.service
        const title = row.target ?? row.title
        const key = JSON.stringify([row.protocol, service, row.method, title, failure.status, failure.reason])
        const problem = problems.get(key)
        if (problem) {
            problem.events.push(event)
            continue
        }
        problems.set(key, {
            key,
            protocol: row.protocol,
            label: row.label,
            method: row.method,
            title,
            service,
            status: failure.status,
            reason: failure.reason,
            tone: /^4\d\d\b/.test(failure.status) ? 'warning' : 'error',
            events: [event],
        })
    }
    return [...problems.values()]
}

export function groupOf(problems: Problem[], eventId: string | undefined): Problem | undefined {
    return problems.find(problem => problem.events.some(event => event.id === eventId))
}

export type OverviewState = 'loading' | 'no-service' | 'waiting' | 'none' | 'problems'

// What the overview says. Nothing is claimed before the data is there, and failed events count as
// traffic although requests without an endpoint are in no counter.
export function overviewState(input: {
    loaded: boolean
    activeServices: string[]
    // number of rows
    problems: number
    // requests, messages and mails of all services
    requests: number
    olderErrors: number
    jobRuns: number
}): OverviewState {
    const { loaded, activeServices, problems, requests, olderErrors, jobRuns } = input
    if (!loaded) {
        return 'loading'
    }
    if (problems > 0) {
        return 'problems'
    }
    if (activeServices.length === 0 && jobRuns === 0) {
        return 'no-service'
    }
    return requests + olderErrors + jobRuns === 0 ? 'waiting' : 'none'
}

export function problemHeading(state: OverviewState, problems: number): string {
    switch (state) {
        case 'waiting': return 'Waiting for traffic'
        case 'problems': return problems === 1 ? '1 problem' : `${problems} problems`
        default: return 'No problems'
    }
}

// The errors that the counters have counted since the start. Only HTTP and WebSocket count what
// Mokapi rejected, the LDAP counter also counts statuses that a script sets.
export function olderErrorCount(services: Service[], websocketMetrics: Metric[] | undefined): number {
    const websocket = (websocketMetrics ?? [])
        .filter(metric => metric.name.startsWith('websocket_messages_error_total'))
        .reduce((sum, metric) => sum + Number(metric.value), 0)
    return sumServiceMetric(services.filter(s => s.type === 'http'), 'requests_errors_total') + websocket
}

export interface ProtocolTile {
    type: ServiceType | 'jobs'
    label: string
    count: number
    // of the kept events, like the table, so both always agree
    failed: number
    // unix seconds
    lastActivity?: number
}

const tileLabels: Record<ServiceType, string> = {
    http: 'HTTP requests',
    kafka: 'Kafka messages',
    mqtt: 'MQTT messages',
    websocket: 'WebSocket messages',
    mail: 'Mails',
    ldap: 'LDAP requests',
}

// One tile per active protocol and one for jobs that ran. Count and last activity come from the
// metrics, the failed events from the table.
export function protocolTiles(
    activeServices: string[],
    services: Service[],
    jobs: { runs: number, lastRun?: number },
    problems: Problem[],
): ProtocolTile[] {
    const failed = (protocol: TimelineProtocol) => problems
        .filter(p => p.protocol === protocol)
        .reduce((sum, p) => sum + p.events.length, 0)

    const tiles: ProtocolTile[] = (Object.keys(tileLabels) as ServiceType[])
        .filter(type => activeServices.includes(type))
        .map(type => {
            const ofType = services.filter(s => s.type === type)
            const { count, last } = protocolMetrics[type]
            return {
                type,
                label: tileLabels[type],
                count: sumServiceMetric(ofType, count.key),
                failed: failed(type),
                lastActivity: latestTimestamp(ofType, last.key),
            }
        })

    const failedRuns = failed('job')
    if (jobs.runs > 0 || failedRuns > 0) {
        tiles.push({ type: 'jobs', label: 'Job runs', count: jobs.runs, failed: failedRuns, lastActivity: jobs.lastRun })
    }
    return tiles
}

// `38 min`, in the largest unit
function formatDuration(seconds: number): string {
    const units: [number, string][] = [[86400, 'd'], [3600, 'h'], [60, 'min']]
    const [size, unit] = units.find(([size]) => seconds >= size) ?? [1, 's']
    return `${Math.floor(seconds / size)} ${unit}`
}

export function formatAgo(time: string | number, now: number): string {
    const seconds = Math.floor((now - new Date(time).getTime()) / 1000)
    return seconds < 5 ? 'just now' : `${formatDuration(seconds)} ago`
}

// the time of day, with the date if it isn't today
export function formatClock(time: string | number, now: number): string {
    const date = dayjs(time)
    return date.format(date.isSame(now, 'day') ? 'HH:mm:ss' : 'MM-DD HH:mm:ss')
}

// The key of a Kafka message. Its row has none, messages with different keys share it.
export function keyOf(event: ServiceEvent): string | undefined {
    return panelKind(event) === 'kafka-message' ? kafkaKey(event.data as KafkaMessageData) : undefined
}

// The payload of an event as it was received: the body of an HTTP request or the value of a message.
export function bodyOf(event: ServiceEvent): { content: string, contentType: string } | undefined {
    if (event.traits.namespace === 'http') {
        const request = (event.data as HttpEventData).request
        return request.body ? { content: request.body, contentType: request.contentType ?? 'text/plain' } : undefined
    }
    const message = (event.data as { message?: { value?: string, binary?: string } }).message
    const content = message ? rawValue(message) : ''
    return content ? { content, contentType: isJson(content) ? 'application/json' : 'text/plain' } : undefined
}

function isJson(value: string): boolean {
    try {
        JSON.parse(value)
        return true
    } catch {
        return false
    }
}
