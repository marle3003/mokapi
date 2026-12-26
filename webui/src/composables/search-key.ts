// The key of a search result is the `selected` of the address of the search. Only events and files have an id, so the
// key of every other result describes it, and a link works for a result that isn't on the first page:
//
//   event:<namespace>:<id>             a request, message, mail, job run or log entry (no namespace for the log of Mokapi)
//   config:<id>                        a file
//   <protocol>:<service>               a service
//   http:<service>:<method>:<path>     a path (no method) or an operation
//   <protocol>:<service>:<name>        a topic (Kafka, MQTT), a channel (WebSocket), a mailbox or an LDAP entry (its DN)
//
// Every part is URL encoded, so `:` and `/` in a name can't be mistaken for a separator.

export type SearchProtocol = 'http' | 'kafka' | 'mqtt' | 'websocket' | 'mail' | 'ldap'

const protocols: SearchProtocol[] = ['http', 'kafka', 'mqtt', 'websocket', 'mail', 'ldap']

// What a result is about, the right side of the search is built from it.
export type SearchTarget =
    | { kind: 'event', namespace: string, id: string }
    | { kind: 'config', id: string }
    | { kind: 'service', protocol: SearchProtocol, service: string }
    // an HTTP path, or one of its operations if it has a method
    | { kind: 'path', service: string, path: string, method?: string }
    // a topic, a channel, a mailbox or an LDAP entry, named by `name`
    | { kind: 'entry', protocol: Exclude<SearchProtocol, 'http'>, service: string, name: string }

const entryParameters: Record<Exclude<SearchProtocol, 'http'>, string> = {
    kafka: 'topic', mqtt: 'topic', websocket: 'channel', mail: 'mailbox', ldap: 'entry',
}

function isProtocol(value: string | undefined): value is SearchProtocol {
    return protocols.includes(value as SearchProtocol)
}

// The target of a result, undefined for a result that the dashboard has no view for.
export function searchTarget(item: Pick<SearchItem, 'params'>): SearchTarget | undefined {
    const params = item.params
    switch (params.type) {
        case 'event': return params.id ? { kind: 'event', namespace: params['traits.namespace'] ?? '', id: params.id } : undefined
        case 'config': return params.id ? { kind: 'config', id: params.id } : undefined
    }
    const protocol = params.type
    const service = params.service
    if (!isProtocol(protocol) || !service) {
        return undefined
    }
    if (protocol === 'http') {
        return params.path
            ? { kind: 'path', service, path: params.path, method: params.method?.toUpperCase() || undefined }
            : { kind: 'service', protocol, service }
    }
    // the root entry of a directory has an empty DN
    const name = params[entryParameters[protocol]]
    return name === undefined ? { kind: 'service', protocol, service } : { kind: 'entry', protocol, service, name }
}

export function searchKeyOf(target: SearchTarget): string {
    const parts = partsOf(target).map(encodeURIComponent)
    return parts.join(':')
}

function partsOf(target: SearchTarget): string[] {
    switch (target.kind) {
        case 'event': return ['event', target.namespace, target.id]
        case 'config': return ['config', target.id]
        case 'service': return [target.protocol, target.service]
        case 'path': return ['http', target.service, target.method ?? '', target.path]
        case 'entry': return [target.protocol, target.service, target.name]
    }
}

// The key of a result, undefined for a result that the dashboard has no view for.
export function searchKey(item: Pick<SearchItem, 'params'>): string | undefined {
    const target = searchTarget(item)
    return target && searchKeyOf(target)
}

// The target of a key, undefined if the key doesn't have the form above (a link that someone edited).
export function parseSearchKey(key: string): SearchTarget | undefined {
    let parts: string[]
    try {
        parts = key.split(':').map(decodeURIComponent)
    } catch {
        return undefined
    }
    const [kind, first, second, third] = parts
    if (kind === 'event') {
        return parts.length === 3 && second ? { kind, namespace: first, id: second } : undefined
    }
    if (kind === 'config') {
        return parts.length === 2 && first ? { kind, id: first } : undefined
    }
    if (!isProtocol(kind) || !first) {
        return undefined
    }
    if (parts.length === 2) {
        return { kind: 'service', protocol: kind, service: first }
    }
    if (kind === 'http') {
        return parts.length === 4 && third ? { kind: 'path', service: first, path: third, method: second || undefined } : undefined
    }
    return parts.length === 3 ? { kind: 'entry', protocol: kind, service: first, name: second } : undefined
}
