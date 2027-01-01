import { failureReason, failureTone, reasonLine, rowFailure, type Tone } from '@/composables/event-failure'
import { formatDuration } from '@/composables/usePrettyDate'
import { isStreamResponse } from '../../lib/http-stream'

export type RequestFlag = 'stream' | 'override' | 'deprecated'

// What the request log shows of a request in its row
export interface HttpRequestRow {
    path: string
    query: string
    // why the request failed, not set for a status that a script or an override returns on purpose
    reason?: string
    reasonTone?: Tone
    statusTone?: Tone
    flags: RequestFlag[]
    duration: string
}

export function httpRequestRow(event: ServiceEvent): HttpRequestRow {
    const data = event.data as HttpEventData
    const failure = rowFailure(event)
    return {
        ...requestTarget(data.request.url),
        reason: failure && requestReason(failure),
        reasonTone: failure && failureTone(failure.status),
        statusTone: data.response && statusTone(data.response.statusCode),
        flags: requestFlags(data),
        duration: shortDuration(data),
    }
}

// The color of a status code: only 4xx and 5xx have one
export function statusTone(statusCode: number): Tone | undefined {
    return statusCode >= 400 ? failureTone(String(statusCode)) : undefined
}

// An open stream has no duration yet
export function shortDuration(data: HttpEventData): string {
    return data.open ? 'open' : formatDuration(data.duration)
}

// The host is left to the tooltip and the panel
export function requestTarget(url: string): { path: string, query: string } {
    try {
        const { pathname, search } = new URL(url)
        return { path: pathname, query: search }
    } catch {
        return { path: url, query: '' }
    }
}

// The row has one reason line under the path, the status has a column
function requestReason(failure: EventFailure): string | undefined {
    const line = failureReason(failure, true)
    return line && reasonLine(line)
}

function requestFlags(data: HttpEventData): RequestFlag[] {
    const flags: RequestFlag[] = []
    if (isStreamResponse(data)) {
        flags.push('stream')
    }
    // a skipped override changed nothing
    if (data.override && !data.override.skipped) {
        flags.push('override')
    }
    if (data.deprecated) {
        flags.push('deprecated')
    }
    return flags
}
