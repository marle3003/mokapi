declare interface HttpService extends Service {
    paths?: HttpPath[]
    webhooks?: HttpWebhook[]
    servers: HttpServer[]
    tags: HttpTag[]
}

declare interface HttpPath {
    path: string
    summary: string
    description: string
    operations?: HttpOperationInfo[]
    status: string
    errors?: Error[]
}

declare interface HttpWebhook {
    name: string
    summary?: string
    description?: string
    // missing when the specification defines none
    operations?: HttpWebhookOperationInfo[]
}

declare interface HttpWebhookOperationInfo {
    method: string
    summary?: string
    description?: string
    operationId?: string
    deprecated: boolean
    tags?: string[]
}

// Live override of an operation set in the dashboard: applies after all handlers.
// `statusCode` and `delay` (ms) are missing when unset, `since` is an RFC 3339 time.
declare interface HttpOverride {
    statusCode?: number
    delay?: number
    since: string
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
    override?: HttpOverride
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
    override?: HttpOverride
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

declare interface HttpEventData extends ValidationDetails {
    request: HttpEventRequest
    // missing when a webhook receiver was unreachable or timed out
    response?: HttpEventResponse
    duration: number
    // true while a feed (stream kept open by a script) is open, duration is 0 until it closes
    open?: boolean
    deprecated: boolean
    actions: Action[]
    // how Mokapi came to the response, missing for webhook calls and requests without an operation
    trace?: HttpTraceStep[]
    // the override of the operation that replaced the response, missing when none applied
    override?: HttpEventOverride
    clientIP: string
    // config id of the script that sent a webhook
    script?: string
    error?: string
}

// `delay` in ms. `skipped` is set when a handler started a stream, so the override had no effect.
declare interface HttpEventOverride {
    statusCode?: number
    delay?: number
    skipped?: 'stream'
}

// A step of the trace of a request. A failing step has `error` and is the last one.
declare type HttpTraceStep =
    | HttpTraceOperationStep
    | HttpTraceRequestStep
    | HttpTraceStatusStep
    | HttpTraceContentTypeStep
    | HttpTraceDataStep
    | HttpTraceHandlerStep
    | HttpTraceOverrideStep
    | HttpTraceResponseStep

declare interface HttpTraceOperationStep {
    kind: 'operation'
    error?: string
    method: string
    // path template
    path: string
    operationId?: string
}

declare interface HttpTraceRequestStep {
    kind: 'request'
    error?: string
}

declare interface HttpTraceStatusStep {
    kind: 'status'
    error?: string
    statusCode: number
    reason: 'firstSuccess' | 'default'
}

declare interface HttpTraceContentTypeStep {
    kind: 'contentType'
    error?: string
    contentType?: string
    reason: 'accept' | 'noAccept' | 'wildcard'
    accept?: string
    // the entry of the specification that matched
    matched?: string
}

declare interface HttpTraceDataStep {
    kind: 'data'
    error?: string
    source: 'examples' | 'example' | 'schema' | 'none'
    // name of the picked example, `examples` is how many there are
    example?: string
    examples?: number
    // number of items of a stream
    items?: number
}

declare interface HttpTraceHandlerStep {
    kind: 'handler'
    error?: string
    tags?: Tags
    // milliseconds
    duration?: number
    changes?: HttpTraceChange[]
    moreChanges?: number
    startedStream?: boolean
    stoppedPropagation?: boolean
    // index into `actions`, missing for a handler without an action
    action?: number
    // the response before the first handler ran as JSON, like the second parameter of an action.
    // Only the first handler step has it.
    before?: string
}

// The override of the operation, after the handlers. Its `changes` are against the response before it
// (the response after the last handler, or the one Mokapi built when no handler ran).
declare interface HttpTraceOverrideStep {
    kind: 'override'
    // a failing override (status code the specification doesn't define) is the last step
    error?: string
    statusCode?: number
    // milliseconds
    delay?: number
    // set when a handler started a stream, so the override had no effect
    skipped?: 'stream'
    changes?: HttpTraceChange[]
    moreChanges?: number
    // the response before and after the override as JSON, like `before` of a handler step.
    // Only set when the override has changes.
    before?: string
    after?: string
    // milliseconds from the start of the delay, only when the request ended during the delay
    elapsed?: number
}

declare interface HttpTraceResponseStep {
    kind: 'response'
    error?: string
    // key of the specification: 404, 4XX or default
    response?: string
    contentTypeSource?: 'header' | 'negotiated'
    bodySource?: 'data' | 'body' | 'stream' | 'none'
}

declare interface HttpTraceChange {
    path: string
    kind: 'added' | 'removed' | 'changed' | 'replaced' | 'set'
    // JSON encoded and cut by Mokapi
    old?: string
    new?: string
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


