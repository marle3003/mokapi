import { isStreamResponse } from './http-stream'

interface Event {
    id: string;
    traits: Traits;
    time: string;
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- event data differs per namespace (http, kafka, mail, ...)
    data: any
    failure?: { status: string, reason: string }
}

interface Label {
    name: string
    value: string
}

export interface Query {
    labels: Label[]
    http?: HttpEventFilter
    // true keeps only failed events, false only the others
    failed?: boolean
}

export interface HttpEventFilter {
    methods?: string[]
    url?: string
    requestHeaders?: { name: string, value: string }[]
    statusCode?: string
    responseHeaders?: { name: string, value: string }[]
    clientIP?: string
    // false leaves out webhook calls, so the log shows incoming requests only
    webhook?: boolean
    // true keeps only streamed responses, false leaves them out
    stream?: boolean
}

export type EventOrder = 'newest' | 'oldest'

// The events are stored newest first, like the dashboard API lists them. The order is applied
// before the page is cut, so `total` and the page boundaries are the same rule as in the API.
// Not toReversed(): the E2E mock runs in goja, which has no ES2023.
export function pageOfEvents<T>(matching: T[], { page, size, order }: { page: number, size: number, order?: EventOrder }): { items: T[], total: number } {
    const ordered = order === 'oldest' ? matching.slice().reverse() : matching
    return { items: ordered.slice((page - 1) * size, page * size), total: matching.length }
}

export function match(e: Event, q?: Query): boolean {
    if (isStreamMessage(e) && !q?.labels.some(l => l.name === 'streamId')) {
        return false
    }
    if (!q) {
        return true
    }

    if (!matchTraits(e, q.labels)) {
        return false
    }
    if (q.failed !== undefined && q.failed !== !!e.failure) {
        return false
    }
    if (q.http && e.traits.namespace === 'http') {
        if (q.http.webhook === false && e.traits.webhook) {
            return false
        }
        if (q.http.webhook === true && !e.traits.webhook) {
            return false
        }
        if (q.http.stream !== undefined && isStreamResponse(e.data) !== q.http.stream) {
            return false
        }
        if (q.http.methods) {
            if (!q.http.methods.includes(e.data.request.method)) {
                return false
            }
        }
        if (q.http.url) {
            if (!e.data.request.url.match(q.http.url)) {
                return false
            }
        }
        if (q.http.requestHeaders) {
            if (!e.data.request.parameters) {
                return false
            }
            for (const h of q.http.requestHeaders) {
                // eslint-disable-next-line @typescript-eslint/no-explicit-any -- event data differs per namespace (http, kafka, mail, ...)
                const found = e.data.request.parameters.some((x: any) => x.type === 'header' && headerMatches(h, x.name, x.raw))
                if (!found) {
                    return false
                }
            }
        }
        if (q.http.responseHeaders) {
            if (!e.data.response?.headers) {
                return false
            }
            for (const h of q.http.responseHeaders) {
                const found = Object.entries(e.data.response.headers as Record<string, string>)
                    .some(([name, value]) => headerMatches(h, name, value))
                if (!found) {
                    return false
                }
            }
        }
        if (q.http.statusCode) {
            // a webhook call without a response matches no status code
            if (!e.data.response) {
                return false
            }
            const statusCode = e.data.response.statusCode
            if (!matchList(q.http.statusCode, value => matchStatusCode(statusCode, value))) {
                return false
            }
        }
        if (q.http.clientIP) {
            const clientIP = e.data.clientIP
            if (!matchList(q.http.clientIP, value => value.includes('/') ? cidrMatch(clientIP, value) : clientIP === value)) {
                return false
            }
        }
    }
    return true
}

// The messages of a stream are only reachable through their stream, so a log of requests,
// counts and search never contain them. Same rule as the stream store in runtime/events.
function isStreamMessage(e: Event): boolean {
    return e.traits.namespace === 'http' && e.traits.type === 'stream-message'
}

// A name given several times (e.g. several APIs) matches any of its values, every name has to match.
export function matchTraits(e: ServiceEvent, labels: Label[]) {
    return labels.every(({ name }) => labels.some(l => l.name === name && e.traits[name] === l.value))
}

// A comma separated filter for a value an event has only once (status code, client IP): one of the
// entries without "!" has to match, if there are any, and no entry with "!" may match. An entry for
// which `matches` returns undefined is ignored. Same rule as parseValueList in api/handler_events.go.
function matchList(list: string, matches: (value: string) => boolean | undefined): boolean {
    let included: boolean | undefined
    for (const entry of list.split(',').map(x => x.trim()).filter(x => x)) {
        const excluded = entry[0] === '!'
        const matched = matches(excluded ? entry.substring(1) : entry)
        if (matched === undefined) {
            continue
        }
        if (!excluded) {
            included = included || matched
        } else if (matched) {
            return false
        }
    }
    return included ?? true
}

// A status code ("200"), a class ("2xx") or a range ("200-299"), undefined for a malformed range
function matchStatusCode(statusCode: number, value: string): boolean | undefined {
    if (value.length === 3 && value.includes('xx')) {
        value = `${value[0]}00-${value[0]}99`
    }
    if (!value.includes('-')) {
        return statusCode.toString() === value
    }
    const parts = value.split('-').map(x => x.trim())
    if (parts.length !== 2) {
        return undefined
    }
    return statusCode >= parseInt(parts[0]!) && statusCode <= parseInt(parts[1]!)
}

// The name is compared case-insensitively, the value exactly; without a filter value only
// the presence of the header counts. Same rule as headerFilter in api/handler_events.go.
function headerMatches(filter: Label, name: string, value: string | undefined): boolean {
    if (filter.name.toLowerCase() !== name.toLowerCase()) {
        return false
    }
    return !filter.value || value === filter.value
}

function cidrMatch(ip: string, cidr: string): boolean {
    const parts: string[] = cidr.split('/');
    if (parts.length !== 2) {
        return false
    }

    const [range, bitsStr] = parts;
    const bits: number = parseInt(bitsStr!, 10);

    if (isNaN(bits) || bits < 0 || bits > 32) {
        return false
    }

    const mask: number = ~(2 ** (32 - bits) - 1);

    return (ipToInt(ip) & mask) === (ipToInt(range!) & mask);
}

function ipToInt(ip: string): number {
    return ip
        .split('.')
        .map((octet) => parseInt(octet, 10))
        .reduce((acc, octet) => (acc << 8) + octet, 0);
}