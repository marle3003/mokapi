export function formatOffset(ms: number): string {
  return `+${ms} ms`
}

export function byteLength(body: string): number {
  return new TextEncoder().encode(body).length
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

// Tells that the store of the path dropped the oldest messages: `sent` counts all messages of the
// stream, `kept` the ones the events endpoint still returns.
export function evictionText(sent: number | undefined, kept: number): string | undefined {
  if (sent === undefined || sent <= kept) {
    return undefined
  }
  const dropped = sent - kept
  return `${sent} events sent, the oldest ${dropped} ${dropped === 1 ? 'is' : 'are'} no longer kept`
}

// The Streaming tab is only shown for services with at least one streaming operation.
export function hasStreamingOperations(service: HttpService | undefined): boolean {
  return service?.paths?.some(p => p.operations?.some(o => o.streaming)) ?? false
}
