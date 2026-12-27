import { apps as httpServices } from './http'
import { clusters as kafkaClusters } from './kafka'
import { clusters as mqttClusters } from './mqtt'
import { services as websocketServices } from './websocket'
import { services as mailServices } from './mail'
import { servers as ldapServers, entries as ldapEntries, isPasswordAttribute } from './ldap'
import { events, configs, unlistedConfigs, type MockConfig, type MockEvent } from './dashboard-data'
import { logEntries } from './logs'
import { match } from '../../lib/events'

// The documents of the search: what the index of runtime/ holds, built from the data of the other mocks,
// so a result and the service, the event or the file behind it are the same data.

export type Group = 'recorded' | 'defined' | 'files'

// the protocols of the filter, in the order of the facet
export const protocols = ['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail']

// An item of the answer as api/handler_search.go sends it, without the matched text and the event.
export interface SearchItem {
    type: string
    domain?: string
    title: string
    description?: string
    params: Record<string, string>
    time?: string
}

export interface SearchDocument {
    group: Group
    // of a definition and of an event of a protocol, files and job runs have none
    protocol?: string
    item: SearchItem
    // the indexed text by field name. Like in the index the filters type and traits.namespace are found, but give no matched text.
    fields: Record<string, string>
    // the event of a recorded result, as /api/events lists it
    event?: MockEvent
}

const typeLabels: Record<string, string> = {
    http: 'HTTP', kafka: 'Kafka', mqtt: 'MQTT', websocket: 'Websocket', ldap: 'LDAP', mail: 'Mail'
}

interface Described { summary?: string, description?: string }
interface Operation extends Described { method: string }
interface HttpPath extends Described { path: string, operations: Operation[] }
interface Channel extends Described { name: string }
interface Service extends Described { name: string }

// like BuildDescription in runtime/runtime_search.go: the parts once, cut at 150 characters between two words
function describe(...parts: (string | undefined)[]): string | undefined {
    const unique: string[] = []
    for (const part of parts) {
        const text = (part ?? '').split(/\s+/).filter(x => x).join(' ')
        if (text && unique.indexOf(text) < 0) {
            unique.push(text)
        }
    }
    const text = unique.join(' ')
    if (text.length <= 150) {
        return text || undefined
    }
    let cut = ''
    for (const word of text.split(' ')) {
        if (cut.length + word.length + 1 > 150) {
            break
        }
        cut = cut ? `${cut} ${word}` : word
    }
    return `${cut}...`
}

function present(fields: Record<string, string | undefined>): Record<string, string> {
    const result: Record<string, string> = {}
    for (const [name, value] of Object.entries(fields)) {
        if (value) {
            result[name] = value
        }
    }
    return result
}

function defined(protocol: string, item: Omit<SearchItem, 'type' | 'params'>, params: Record<string, string>, fields: Record<string, string | undefined>): SearchDocument {
    return {
        group: 'defined',
        protocol,
        item: { type: typeLabels[protocol]!, ...item, params: { type: protocol, ...params } },
        fields: present({ type: protocol, ...fields })
    }
}

function serviceDocument(protocol: string, service: Service, meta: Record<string, string> = {}): SearchDocument {
    return defined(protocol, { title: service.name, description: describe(service.description) },
        { service: service.name, ...meta }, { name: service.name, description: service.description })
}

function httpDocuments(): SearchDocument[] {
    return httpServices.flatMap(service => [
        serviceDocument('http', service),
        ...(service.paths as HttpPath[]).flatMap(path => [
            defined('http', { domain: service.name, title: path.path, description: describe(path.summary) },
                { service: service.name, path: path.path, methods: path.operations.map(o => o.method).join(',') },
                { path: path.path, summary: path.summary }),
            ...path.operations.map(operation => defined('http',
                { domain: service.name, title: path.path, description: describe(operation.summary, operation.description) },
                { service: service.name, path: path.path, method: operation.method.toUpperCase() },
                { path: path.path, method: operation.method, summary: operation.summary, description: operation.description }))
        ])
    ])
}

function channelDocuments(protocol: string, service: Service, kind: 'topic' | 'channel', channels: Channel[]): SearchDocument[] {
    return channels.map(channel => defined(protocol,
        { domain: service.name, title: `${kind === 'topic' ? 'Topic' : 'Channel'} ${channel.name}`, description: describe(channel.summary, channel.description) },
        { service: service.name, [kind]: channel.name },
        { name: channel.name, summary: channel.summary, description: channel.description }))
}

function asyncApiDocuments(): SearchDocument[] {
    return [
        ...kafkaClusters.flatMap(x => [
            serviceDocument('kafka', x, { topics: String(x.topics.length) }),
            ...channelDocuments('kafka', x, 'topic', x.topics as Channel[])]),
        ...mqttClusters.flatMap(x => [
            serviceDocument('mqtt', x, { topics: String(x.topics.length) }),
            ...channelDocuments('mqtt', x, 'topic', x.topics as Channel[])]),
        ...websocketServices.flatMap(x => [
            serviceDocument('websocket', x, { channels: String(x.channels.length) }),
            ...channelDocuments('websocket', x, 'channel', x.channels as Channel[])])
    ]
}

function mailDocuments(): SearchDocument[] {
    return mailServices.flatMap(service => [
        serviceDocument('mail', service),
        ...service.mailboxes.map(mailbox => defined('mail', { domain: service.name, title: mailbox.name },
            { service: service.name, mailbox: mailbox.name }, { name: mailbox.name }))
    ])
}

// The password of an entry is not searchable, like in runtime/runtime_ldap_search.go.
function ldapDocuments(): SearchDocument[] {
    return ldapServers.flatMap(service => {
        const entries = ldapEntries[service.name] ?? []
        return [
            serviceDocument('ldap', service, { entries: String(entries.length) }),
            ...entries.map(entry => defined('ldap', { domain: service.name, title: entry.dn || 'Root entry' },
                { service: service.name, entry: entry.dn },
                {
                    dn: entry.dn,
                    ...Object.fromEntries(Object.entries(entry.attributes)
                        .filter(([name]) => !isPasswordAttribute(name))
                        .map(([name, values]) => [name, values.join(' ')]))
                }))
        ]
    })
}

// The kind of file, as runtime/runtime_search.go names it: the service that the file defines or its script language.
function sourceOf(config: MockConfig): string {
    const service = /\/api\/services\/([a-z]+)\//.exec(config.data)?.[1]
    switch (service) {
        case 'http': return 'OpenAPI'
        case 'kafka': case 'mqtt': case 'websocket': return 'AsyncAPI'
        case 'mail': return 'Mail'
        case 'ldap': return 'LDAP'
    }
    return /\.(js|ts)$/.test(config.filename) ? 'JavaScript' : ''
}

function fileDocuments(): SearchDocument[] {
    return [...configs, ...unlistedConfigs].map(config => {
        const source = sourceOf(config)
        return {
            group: 'files',
            item: { type: 'Config', domain: config.provider.toUpperCase(), title: config.url, params: { type: 'config', id: config.id, source } },
            // the content of a file that the mock keeps as text, a specification is served from the service
            fields: present({ type: 'config', name: config.url, source, data: config.data.startsWith('http') ? undefined : config.data })
        }
    })
}

const truncated = (text: string, max: number) => text.length > max ? text.slice(0, max - 3) + '...' : text

const mqttRequests: Record<number, string> = { 1: 'Connect', 8: 'Subscribe', 14: 'Disconnect' }

// the title of an event like Title() of its data in Go
function eventTitle(event: MockEvent): string {
    const { namespace, type } = event.traits
    const data = event.data
    if (type === 'log') {
        return `${data.level}: ${truncated(data.message, 50)}`
    }
    switch (namespace) {
        case 'http': return data.request?.url ?? ''
        case 'kafka':
            if (type === 'message') {
                return data.key?.value || data.key?.binary || ''
            }
            return ['JoinGroup', 'SyncGroup'].indexOf(data.header.requestName) >= 0 ? `${data.header.requestName} ${data.request.groupName}` : data.header.requestName
        case 'mqtt': return type === 'message' ? data.topic : mqttRequests[data.type] ?? ''
        case 'websocket':
            if (type === 'message') {
                return data.channel
            }
            return data.type === 'close' ? `Close ${data.channel}` : `Connect to ${data.channel}`
        case 'mail': return data.subject
        case 'ldap': return ldapTitle(data.request)
        case 'job': return data.error ? `Error in: ${data.tags.name}` : data.tags.name
    }
    return ''
}

function ldapTitle(request: { operation: string, filter?: string, dn?: string, value?: string, name?: string, auth?: string, password?: string }): string {
    switch (request.operation) {
        case 'Search': return request.filter ?? ''
        case 'Bind': return `${request.auth} ${request.name} ${request.password}`
        case 'Unbind': return ''
        case 'Compare': return `${request.operation} ${request.value}`
        default: return `${request.operation} ${request.dn}`
    }
}

// The errors of all handlers of a request, one per line, as HttpLog.scriptErrors in Go.
function scriptErrors(actions: { error?: { message: string } }[] | undefined): string {
    return (actions ?? []).flatMap(a => a.error ? [a.error.message] : []).join('\n')
}

// the indexed fields of an event (IndexFields in Go) beside its traits. The title is not indexed.
function eventFields(event: MockEvent): Record<string, string | undefined> {
    const data = event.data
    if (event.traits.type === 'log') {
        return { message: data.message }
    }
    switch (event.traits.namespace) {
        case 'http': return {
            url: data.request?.url, method: data.request?.method, body: data.request?.body,
            'response.body': data.response?.body, statusCode: data.response && String(data.response.statusCode),
            scriptError: scriptErrors(data.actions)
        }
        case 'kafka': return event.traits.type === 'message'
            ? { key: data.key?.value || data.key?.binary, message: data.message?.value || data.message?.binary, messageId: data.messageId }
            : { requestName: data.header?.requestName }
        case 'mqtt': case 'websocket': return { message: data.message?.value }
        case 'mail': return { subject: data.subject, from: data.from, to: (data.to ?? []).join(' '), messageId: data.messageId }
        case 'ldap': return { filter: data.request?.filter, baseDN: data.request?.baseDN, dn: data.request?.dn, name: data.request?.name }
        case 'job': return { name: data.tags?.name }
    }
    return {}
}

// The metadata that the index adds to the parameters of a result (IndexFields of the mail and the LDAP search).
function eventMetadata(event: MockEvent): Record<string, string> {
    if (event.traits.namespace === 'mail') {
        return { messageId: event.data.messageId }
    }
    if (event.traits.namespace === 'ldap' && event.traits.operation === 'search') {
        return { baseDN: event.data.request.baseDN }
    }
    return {}
}

// Like the index, the time is UTC and has no fractions of a second.
function utc(time: string): string {
    return new Date(Date.parse(time)).toISOString().replace(/\.\d{3}Z$/, 'Z')
}

function eventDocument(event: MockEvent): SearchDocument {
    const traits = Object.entries(event.traits)
    const namespace = event.traits.namespace ?? ''
    return {
        group: 'recorded',
        protocol: protocols.indexOf(namespace) >= 0 ? namespace : undefined,
        item: {
            type: 'Event',
            domain: namespace === 'job' ? 'Job Execution' : event.traits.name,
            title: eventTitle(event),
            time: utc(event.time),
            params: {
                type: 'event',
                id: event.id,
                ...Object.fromEntries(traits.map(([name, value]) => [`traits.${name}`, value])),
                ...eventMetadata(event)
            }
        },
        fields: {
            type: 'event',
            ...Object.fromEntries(traits.map(([name, value]) => [`traits.${name}`, value])),
            ...present(eventFields(event))
        },
        event
    }
}

// Recorded results come newest first, events of the same time by id, like the sort of the index.
// The messages of a stream are only reachable through their stream, so the index doesn't hold them either.
function eventDocuments(): SearchDocument[] {
    const time = (d: SearchDocument) => Date.parse(d.event!.time)
    return [...events, ...logEntries].filter(e => match(e)).map(eventDocument)
        .sort((a, b) => time(b) - time(a) || (a.event!.id < b.event!.id ? -1 : 1))
}

// The other groups have no score in the mock: they stay as built, a service before its paths, topics and so on.
export const searchDocuments: SearchDocument[] = [
    ...eventDocuments(),
    ...httpDocuments(),
    ...asyncApiDocuments(),
    ...mailDocuments(),
    ...ldapDocuments(),
    ...fileDocuments()
]
