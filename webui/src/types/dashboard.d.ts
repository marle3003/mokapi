import type { Response } from "@/composables/fetch"
import type { Ref } from "vue"
import type { EventOrder } from "../../lib/events"

export interface Dashboard {
    getAppInfo(): AppInfoResponse

    getServices(type?: ServiceType, doRefresh?: boolean): ServicesResult
    getService(name: string, type: ServiceType): ServiceResult
    getLdapEntry(serviceName: string, dn: string): LdapEntryResult

    getHttpOperations(serviceName: string, path?: string, method?: string): HttpOperationsResult
    getHttpWebhooks(serviceName: string, name: string, method?: string): HttpOperationsResult
    getKafkaChannel(serviceName: string, topicName: string): KafkaChannelResult
    getKafkaTopic(serviceName: string, topicName: string): KafkaTopicResult
    getKafkaGroup(serviceName: string, groupName: string): KafkaGroupResult
    getKafkaClient(serviceName: string, clientId: string): KafkaClientResult

    getEvents(query?: EventQuery): EventsResult
    getEvent(id: string): EventResult

    getExample(request: ExampleRequest): ExampleResult

    getMailbox(service: string, mailbox: string): MailboxResult
    getMailboxMessages(service: string, mailbox: string): MailboxMessagesResult
    getMail(messageId: string): MailResult
    getAttachmentUrl(messageId: string, name: string): string

    getMetrics(query: string): Response

    getJobs(): JobsResult

    getConfigs(): ConfigsResult 
    getConfig(id: string): ConfigResult
    getConfigData(id: string): ConfigDataResult
    getConfigDataUrl(id: string): string

    getSystemMemory(): SystemResult<SystemMemory>
    getSystemConfig(): SystemResult<StartupReport>

    getBrunoCollectionUrl(type: 'http' | 'websocket', serviceName: string, params?: URLSearchParams): Ref<string | null>
}

export interface AppInfo {
    version: string
    activeServices: string[]
    search: Feature
    playground: Feature
}

export interface Feature {
    enabled: boolean
}

export interface AppInfoResponse {
    data: AppInfo
    isLoading: boolean
    error: string
    close: () => void
}

export interface ServicesResult {
    services: Ref<Service[]>
    isLoading: Ref<boolean>
    close(): void
}

export interface ServiceResult {
    // stays after a failed reload, is null once Mokapi doesn't know the service anymore
    service: Ref<Service | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds. Not set for an unknown service, see notFound
    error: Ref<string | null>
    // the service doesn't exist (HTTP 404, or not in the recording of the demo)
    notFound: Ref<boolean>
    // asks again, e.g. after a failed request
    refresh(): void
    close(): void
}

export interface LdapEntryResult {
    // stays after a failed reload, is null once the directory doesn't have the entry anymore
    entry: Ref<LdapEntry | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds. Not set for an unknown entry, see notFound
    error: Ref<string | null>
    // the service or the entry doesn't exist (HTTP 404, or the demo, which has no search)
    notFound: Ref<boolean>
    // asks again, e.g. after a failed request
    refresh(): void
    close(): void
}

export interface HttpOperationsResult {
    // stays after a failed reload
    operations: Ref<HttpOperation[] | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // loads the operations again, e.g. after an override was set (nothing to do in the demo)
    refresh(): void
    close(): void
}

export interface KafkaChannelResult {
    channel: Ref<KafkaChannel | null>
    isLoading: Ref<boolean>
    close(): void
}

export interface KafkaTopicResult {
    topic: Ref<KafkaTopic | null>
    isLoading: Ref<boolean>
    close(): void
}

export interface KafkaGroupResult {
    group: Ref<KafkaGroup | null>
    isLoading: Ref<boolean>
    close(): void
}

export interface KafkaClientResult {
    client: Ref<KafkaClient | null>
    isLoading: Ref<boolean>
    close(): void
}

export interface EventsResult {
    // false until the events have arrived once, so an empty list is not taken for a failed request
    hasData: Ref<boolean>
    data: Ref<ServiceEventPage>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // asks again, e.g. after a failed request
    refresh(): void
    close(): void
}

export interface EventResult {
    // stays after a failed reload, is null once Mokapi doesn't have the event anymore
    event: Ref<ServiceEvent | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds. Not set for an unknown event, see notFound
    error: Ref<string | null>
    // the event doesn't exist (HTTP 404, or not in the recording of the demo)
    notFound: Ref<boolean>
    // asks again, e.g. after a failed request
    refresh(): void
    close(): void
}

export interface ExampleResult {
    data: Example[]
    error: string | null
    isLoading: boolean
    next:  () => void
}

export interface Example {
    contentType: string
    value: string
    error?: string
}

export interface ExampleRequest {
    name?: string
    schema: SchemaFormat
    contentTypes?: string[]
}

export interface MailboxResult {
    mailbox: Ref<SmtpMailbox | null>
    isLoading: Ref<boolean>
}

export interface MailboxMessagesResult {
    messages: Ref<MessageInfo[]>
    isLoading: Ref<boolean>
    close(): void
}

export interface MailResult {
    // stays after a failed reload, is null once Mokapi doesn't have the mail anymore
    mail: Ref<Message | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds. Not set for an unknown mail, see notFound
    error: Ref<string | null>
    // the mail doesn't exist (HTTP 404, or not in the recording of the demo)
    notFound: Ref<boolean>
    // asks again, e.g. after a failed request
    refresh(): void
    close(): void
}

export interface JobsResult {
    // null while loading and after a failed request, the view keeps the last list itself
    data: Ref<JobInfo[] | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // HTTP status of the failed request, none if it never reached Mokapi
    status: Ref<number | undefined>
    // asks again, e.g. after a failed request
    retry(): void
    close: () => void
}

export interface ConfigsResult {
    // null until the files have arrived once, stays after a failed reload
    data: Ref<Config[] | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // HTTP status of the failed request, none if it never reached Mokapi
    status: Ref<number | undefined>
    // asks again, e.g. after a failed request
    retry(): void
    close: () => void
}

// What the System view loads: the last answer, which stays after a failed reload.
export interface SystemResult<T> {
    // null until the answer has arrived once
    data: Ref<T | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // HTTP status of the failed request, none if it never reached Mokapi
    status: Ref<number | undefined>
    // asks again, e.g. after a failed request or for Refresh
    retry(): void
    close: () => void
}

export interface ConfigResult {
    config: Ref<Config | null>
    isLoading: Ref<boolean>
    close: () => void
}

export interface ConfigDataResult {
    // the content of the file as it is, also a broken one. Stays after a failed reload
    data: Ref<string | null>
    isLoading: Ref<boolean>
    // why the latest request failed, null again once one succeeds
    error: Ref<string | null>
    // HTTP status of the failed request, 404 for a file that is gone
    status: Ref<number | undefined>
    // asks again, e.g. after a failed request
    retry(): void
    close: () => void
}

export interface BrunoCollection {
    serviceName: string
    content: string
}

export interface EventQuery {
    labels: Label[]
    http?: HttpEventFilter

    page: number
    size: number
    order?: EventOrder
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
    // false leaves out webhook calls (incoming requests only), true keeps only webhook calls
    webhook?: boolean
    // true keeps only streamed responses, false leaves them out
    stream?: boolean
}
