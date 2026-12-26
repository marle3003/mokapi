import type { SearchTarget } from './search-key'

// What the right side of the search says about a result that it can't show (yet) or that has no title of its own.

// What an event is called while it is loading, gone or failed, as its panel names it in `<subject> not found`. A result that
// the list has tells the type of its event, a link to a result that isn't on the page has the namespace only.
export function eventSubject(namespace: string, type: string | undefined): string {
    if (type === 'log') {
        return 'Log entry'
    }
    switch (namespace) {
        case 'http': return 'HTTP request'
        case 'kafka': return type === 'request' ? 'Kafka request' : type === 'message' ? 'Kafka message' : 'Kafka event'
        case 'mqtt': return type === 'request' ? 'MQTT request' : type === 'message' ? 'MQTT message' : 'MQTT event'
        case 'websocket': return type === 'message' ? 'WebSocket message' : 'WebSocket event'
        case 'ldap': return 'LDAP request'
        case 'mail': return 'Mail'
        case 'job': return 'Job'
        default: return 'Event'
    }
}

// The root entry of a directory has an empty DN.
export function ldapEntryTitle(dn: string): string {
    return dn || 'Root entry'
}

// The service that a result is shown in, which the right side loads: the view of a path, a topic, a channel, a mailbox or the
// overview of a service needs it. An LDAP entry, an event and a file load themselves.
export function serviceOf(target: SearchTarget | undefined): { type: ServiceType, name: string } | undefined {
    switch (target?.kind) {
        case 'service': return { type: target.protocol, name: target.service }
        case 'path': return { type: 'http', name: target.service }
        case 'entry': return target.protocol === 'ldap' ? undefined : { type: target.protocol, name: target.service }
        default: return undefined
    }
}
