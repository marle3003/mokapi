import { failureTone, type Tone } from '@/composables/overview'
import { isStreamResponse } from '../../lib/http-stream'

// The status of a failure whose handler threw an error, as Mokapi writes it in
// engine/common/failure.go. The client may have got a normal response.
export const scriptErrorStatus = 'Script error'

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
    const failure = event.failure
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

// `1 ms`, `1.2 s` or `2 min`, truncated like the other durations. An open stream has none yet.
export function shortDuration(data: HttpEventData): string {
    const ms = data.duration
    if (data.open) {
        return 'open'
    }
    if (ms < 1000) {
        return `${ms} ms`
    }
    if (ms < 60000) {
        return `${(Math.floor(ms / 100) / 10).toFixed(1)} s`
    }
    return `${Math.floor(ms / 60000)} min`
}

// The host is left to the tooltip and the panel
function requestTarget(url: string): { path: string, query: string } {
    try {
        const { pathname, search } = new URL(url)
        return { path: pathname, query: search }
    } catch {
        return { path: url, query: '' }
    }
}

function requestReason({ status, reason }: EventFailure): string {
    return status === scriptErrorStatus ? `${scriptErrorStatus}: ${reason}` : reason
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
