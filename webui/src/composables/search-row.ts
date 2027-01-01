import { configLabel } from './breadcrumb'
import { failedStatusTone, failureReason, failureTone, reasonLine, rowFailure, type Tone } from './event-failure'
import { protocolLabel, type SearchResultItem } from './search'
import { searchKeyOf, searchTarget, type SearchTarget } from './search-key'
import { describeEvent, eventProtocol, timelineProtocols } from './timeline'
import { formatClock } from './usePrettyDate'

// A result of the search as one row of the list, in two lines. First: badge, title, status. Second: time, service and the
// matched text. The reason of a failed event replaces the second line.
export interface SearchRow {
    key: string
    // the HTTP method, otherwise the protocol, `API` for a service, `File`, `Job` or `Log`
    badge: string
    // the badge is the method of an HTTP request or operation, which has its color
    method?: string
    title: string
    // the text that the title shortens: the URL with its host, the path of a file
    tooltip: string
    // only a recorded result has one
    status?: { text: string, tone?: Tone }
    // why the event failed, in the color of the failure
    reason?: { text: string, tone: Tone }
    time?: string
    service?: string
    matches: MatchPart[]
}

export interface MatchPart {
    text: string
    marked: boolean
}

type RowParts = Pick<SearchRow, 'badge' | 'title'> & Partial<Pick<SearchRow, 'method' | 'tooltip' | 'status' | 'reason' | 'service'>>

// The row of a result, none for a result that has no view (see `searchTarget`).
export function searchRow(item: SearchResultItem, now: number): SearchRow | undefined {
    const target = searchTarget(item)
    if (!target) {
        return undefined
    }
    const parts = target.kind === 'event' ? eventParts(item) : definitionParts(item, target)
    return {
        key: searchKeyOf(target),
        tooltip: parts.title,
        time: item.time ? formatClock(item.time, now) : undefined,
        matches: matchParts(item.fragments?.length ? item.fragments : item.description ? [item.description] : undefined),
        ...parts,
    }
}

// The URL of a request without its host: path and query. The tooltip has the whole URL.
export function urlWithoutHost(url: string): string {
    try {
        const { pathname, search } = new URL(url)
        return pathname + search
    } catch {
        return url
    }
}

function eventParts(item: SearchResultItem): RowParts {
    const { event } = item
    if (item.params['traits.type'] === 'log') {
        return { badge: 'Log', title: item.title, service: item.domain }
    }
    // an event of a namespace that the dashboard doesn't know has no row of the timeline
    return event && eventProtocol(event) ? recordedParts(item, event) : keptlessParts(item)
}

function recordedParts(item: SearchResultItem, event: ServiceEvent): RowParts {
    const row = describeEvent(event)
    const isRequest = row.protocol === 'http'
    const title = isRequest ? urlWithoutHost(item.title) : row.title || row.label
    const status = row.status && { text: row.status.text, tone: failedStatusTone(event.failure) }
    const failure = rowFailure(event)
    const reason = failure && failureReason(failure, status !== undefined)
    return {
        badge: row.method ?? row.label,
        method: row.method,
        title,
        tooltip: isRequest ? item.title : title,
        status,
        reason: failure && reason && { text: reasonLine(reason), tone: failureTone(failure.status) },
        service: row.service,
    }
}

// An event that the store no longer keeps: the title of the result, its method and protocol are all that is known.
function keptlessParts(item: SearchResultItem): RowParts {
    const namespace = item.params['traits.namespace']
    const method = item.params['traits.method']
    const isRequest = namespace === 'http' && method !== undefined
    const title = isRequest ? urlWithoutHost(item.title) : item.title
    return {
        badge: method ?? (namespace === 'job' ? 'Job' : timelineProtocols.find(p => p.id === namespace)?.label ?? 'Event'),
        method,
        title,
        tooltip: isRequest ? item.title : title,
        service: namespace === 'job' ? undefined : item.domain,
    }
}

function definitionParts(item: SearchResultItem, target: Exclude<SearchTarget, { kind: 'event' }>): RowParts {
    switch (target.kind) {
        case 'config': return { badge: 'File', title: configLabel(item.title), tooltip: item.title, service: item.params.source || undefined }
        case 'service': return { badge: 'API', title: item.title }
        case 'path': return { badge: target.method ?? 'HTTP', method: target.method, title: item.title, service: item.domain }
        case 'entry': return { badge: protocolLabel(target.protocol), title: item.title, service: item.domain }
    }
}

// What stands before the matched text in the second line: time and service, whatever the result has.
export function metaLine(row: Pick<SearchRow, 'time' | 'service'>): string {
    return [row.time, row.service].filter(Boolean).join(' · ')
}

const entities: Record<string, string> = { '&lt;': '<', '&gt;': '>', '&#34;': '"', '&#39;': "'", '&amp;': '&' }

// The matched text of the index has the matches in <mark>, the rest is written with html.EscapeString of Go.
export function matchParts(fragments: string[] | undefined): MatchPart[] {
    if (!fragments?.length) {
        return []
    }
    const unescape = (text: string) => text.replace(/&(?:lt|gt|#34|#39|amp);/g, entity => entities[entity])
    return fragments.join(' ... ').split(/<mark>(.*?)<\/mark>/s)
        .map((text, i) => ({ text: unescape(text), marked: i % 2 === 1 }))
        .filter(part => part.text !== '')
}
