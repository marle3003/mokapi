// Same limit as `defaultBodyLimit` in providers/openapi/log.go: the log keeps events only up to
// this many sent bytes.
export const streamCutOffHint = 'Stream cut off at 1 MiB, later events are not logged'

export function formatOffset(ms: number): string {
  return `+${ms} ms`
}

export function byteLength(body: string): number {
  return new TextEncoder().encode(body).length
}

// The log keeps only the start of a stream that exceeds the limit, so `size` (all sent bytes) is
// larger than the logged body.
export function isStreamCutOff(size: number, body: string | undefined): boolean {
  return size > byteLength(body ?? '')
}

// Event and Id columns only make sense for SSE, JSONL and JSON-seq events have neither.
export function hasSseColumns(events: HttpStreamEvent[]): boolean {
  return events.some(e => e.event !== undefined || e.id !== undefined)
}

export function oneLine(data: string | undefined): string {
  return (data ?? '').replace(/\s*\n\s*/g, ' ')
}

// Lets HttpBody pretty-print JSON data, anything else is shown as is.
export function expandedContentType(data: string | undefined): string {
  try {
    JSON.parse(data ?? '')
    return 'application/json'
  } catch {
    return 'text/plain'
  }
}
