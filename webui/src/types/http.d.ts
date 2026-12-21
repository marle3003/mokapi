declare interface HttpService extends Service {
    paths: HttpPath[]
    webhooks?: HttpWebhook[]
    servers: HttpServer[]
    tags: HttpTag[]
}

declare interface HttpPath {
    path: string
    summary: string
    description: string
    operations: HttpOperationInfo[]
    status: string
    errors?: Error[]
}

declare interface HttpWebhook {
    name: string
    summary?: string
    description?: string
    operations: HttpWebhookOperationInfo[]
}

declare interface HttpWebhookOperationInfo {
    method: string
    summary?: string
    description?: string
    operationId?: string
    deprecated: boolean
    tags?: string[]
}

declare interface HttpOperationInfo {
    method: string
    summary: string
    description: string
    operationId: string
    deprecated: boolean
    tags: string[]
    status: string
    errors?: Error[]
    // true if a response has a streaming media type (SSE, JSONL, JSON-seq)
    streaming?: boolean
    metrics: {
        requests_total: number
        requests_errors_total: number
        request_timestamp: number
    }
}

declare interface HttpOperation {
    method: string
    path: string
    summary: string
    description: string
    operationId: string
    deprecated: boolean
    parameters: HttpParameter[]
    requestBody: HttpRequestBody
    responses: HttpResponse[]
    security: HttpSecurity[]
    tags: string[]
    status: string
    errors?: Error[]
}

declare interface HttpParameter {
    name: string
    type: string
    description: string
    required: boolean
    deprecated: boolean
    style: string
    explode: boolean
    allowReserved: boolean
    schema?: Schema
}

declare interface HttpEventData {
    request: HttpEventRequest
    // missing when a webhook receiver was unreachable or timed out
    response?: HttpEventResponse
    duration: number
    // true while a feed (stream kept open by a script) is open, duration is 0 until it closes
    open?: boolean
    deprecated: boolean
    actions: Action[]
    clientIP: string
    // config id of the script that sent a webhook
    script?: string
    error?: string
}

declare interface HttpEventRequest {
    method: string
    url: string
    contentType: string
    parameters?: HttpEventParameter[]
    body?: string
}

declare interface HttpRequestBody {
    description: string
    contents: HttpMediaType[]
    required: boolean
}

declare interface HttpResponse {
    statusCode: string
    description: string
    contents: HttpMediaType[]
    headers: HttpParameter[]
}

declare interface HttpMediaType {
    type: string
    schema: Schema
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
    example: any
}

declare interface HttpEventParameter {
    name: string
    type: string
    value: string
    raw: string
}

declare interface HttpEventResponse {
    statusCode: number
    body?: string
    size: number
    headers: HttpHeader
    // number of items sent by a streamed response (SSE, JSONL, JSON-seq), including the ones
    // that are no longer kept; the items are events of their own, see HttpStreamEvent
    eventCount?: number
}

// The data of a stream message event (traits type=stream-message and streamId=<request event id>)
declare interface HttpStreamEvent {
    // number of the message in its stream, starting at 1
    index: number
    // ms since the headers were sent
    offset: number
    event?: string
    id?: string
    retry?: string
    data?: string
    // data was cut at 1 MiB
    truncated?: boolean
}

declare interface HttpHeader  {[name: string]: string}

declare interface HttpServer {
    url: string
    description: string
}

declare interface Action {
    duration: number
    tags: Tags
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
    parameters: any[]
    logs: { level: string, message: string}[]
    error?: { message: string }
}

declare interface Truncated {
  truncated: true
  size: number
  sha256: string
  preview: string
}

declare interface Tags { [key: string]: string }

declare interface HttpSecurity {
    [ name: string ]: HttpSecurityScheme
}

declare interface HttpSecurityScheme {
    scopes: string[]
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
    configs: { [ name: string ]: any }
}

declare interface HttpTag {
    name: string
    summary?: string
    description?: string
    parent?: string
    kind?: string
}


