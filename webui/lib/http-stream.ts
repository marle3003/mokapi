// Streaming media types, the same set as `ContentType.IsStreaming()` in media/contentype.go.
const streamFormats: Record<string, string> = {
    'text/event-stream': 'SSE',
    'application/jsonl': 'JSONL',
    'application/x-ndjson': 'JSONL',
    'application/json-seq': 'JSON-seq',
}

export function streamFormat(contentType: string | undefined): string | undefined {
    const mediaType = contentType?.split(';')[0]?.trim().toLowerCase()
    return mediaType ? streamFormats[mediaType] : undefined
}

// A response is a stream when its Content-Type is a streaming media type, no matter how many
// events were sent. The logged header key is always the canonical `Content-Type`.
export function isStreamResponse(data: { response?: { headers?: Record<string, string> } }): boolean {
    return streamFormat(data.response?.headers?.['Content-Type']) !== undefined
}
