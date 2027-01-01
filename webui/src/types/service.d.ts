declare interface Service {
    name: string
    description: string
    version: string
    contact: Contact | null
    type: string
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
    metrics: Record<string, any>
    configs: Config[]
    status?: string
    items?: ServiceItem[]
    webhooks?: ServiceItem[]
}

declare interface ServiceItem {
    name: string
    method?: string
    tags?: string[]
}

declare type ServiceType = 'http' | 'kafka' | 'mqtt' | 'websocket' | 'mail' | 'ldap'

// A violation of a schema, see `ValidationError` in Go (runtime/events)
declare interface ValidationError {
    // the checked part, e.g. `request.body` or `message.key`. Nested reasons have none
    location?: string
    // JSON Pointer into the validated data, empty for the whole of it, missing if the error has no position
    path?: string
    keyword?: string
    message: string
    // nested reasons, of `anyOf`, `oneOf` and `allOf`
    errors?: ValidationError[]
    // the number of nested reasons, only set if `errors` was cut
    errorCount?: number
}

declare interface ValidationDetails {
    validationErrors?: ValidationError[]
    // the number of violations, only set if `validationErrors` was cut
    validationErrorCount?: number
}

declare interface Contact {
    name: string
    url: string
    email: string
}

declare interface Metric {
    name: string
    value: string | number
}

declare interface Label {
    name: string
    value: string
}

declare interface ServiceEventPage {
    items: ServiceEvent[]
    page: number
    size: number
    total: number
}

declare interface ServiceEvent {
    id: string
    data: HttpEventData | KafkaEventData | MqttEventData | WebsocketEventData | SmtpEventData | LdapEventData | JobExecution | LogMessage
    time: string
    traits: Traits
    // id of the event that caused this one (a handler's or job run's effect), missing for a root
    causedBy?: string
    // missing for an event that did not fail
    failure?: EventFailure
}

// Why Mokapi rejected an event or why it failed in Mokapi, in a script or on the way to its receiver
declare interface EventFailure {
    // the short outcome, e.g. "404 Not Found" or "Rejected"
    status: string
    reason: string
}

declare interface Traits {[name: string]: string}

declare interface Config {
    id: string
    url: string
    provider: string
    time: string
    refs?: ConfigRef[]
    tags?: string[]
    // why the newest content of the file is not in use, missing for a file without an error
    error?: ConfigError
}

declare interface ConfigError {
    // one line per error
    message: string
    // of the first error, missing if unknown
    line?: number
    // when Mokapi loaded the version that it still uses, missing if there is none and for scripts
    activeSince?: string
}

declare interface ConfigRef {
    id: string
    url: string
    provider: string
    time: string
}

declare interface LogMessage {
    message: string
    level: string
}

declare interface Error {
    message: string
}