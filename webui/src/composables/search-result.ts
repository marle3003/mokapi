import { fullViewOf } from '@/composables/timeline'

// The route a search result opens, `undefined` for a result without detail page (HTTP log entry,
// unknown type or event namespace). Used by the cards of the search view and the rows of the panel.
export function resultRoute(item: SearchItem) {
    const params = item.params
    switch (params.type) {
        case 'http': return httpRoute(params)
        case 'kafka': return params.topic
            ? { name: 'kafkaTopic', params }
            : { name: 'kafkaService', params }
        case 'mqtt': return params.topic
            ? { name: 'mqttTopic', params }
            : { name: 'mqttService', params }
        case 'websocket': return params.channel
            ? { name: 'websocketChannel', params }
            : { name: 'websocketService', params }
        case 'mail': return params.mailbox
            ? { name: 'smtpMailbox', params: { name: params.mailbox, ...params } }
            : { name: 'mailService', params }
        case 'ldap': return { name: 'ldapService', params }
        case 'config': return { name: 'config', params }
        case 'event': return eventRoute(params)
        default: return undefined
    }
}

function httpRoute(params: SearchItem['params']) {
    if (!params.path) {
        return { name: 'httpService', params }
    }
    const endpoint = params.path.split('/')
    endpoint.shift() // path starts with a slash: remove first empty entry
    if (params.method) {
        endpoint.push(params.method.toLowerCase())
    }
    return { name: 'httpEndpoint', params: { endpoint, ...params } }
}

function eventRoute(params: SearchItem['params']) {
    switch (params['traits.namespace']) {
        case 'http': return params['traits.type'] === 'log' ? undefined : { name: 'httpRequest', params }
        case 'kafka':
        case 'mqtt':
        case 'websocket': return messageOrRequestRoute(params)
        case 'mail': return { name: 'smtpMail', params: { ...params, id: params.messageId } }
        case 'ldap': return { name: 'ldapRequest', params }
        default: return undefined
    }
}

// A message, a request and a connection event open the same full view as in the Timeline, which needs only
// the id and the traits of the event. The search result has them as `traits.*`.
function messageOrRequestRoute(params: SearchItem['params']) {
    const traits = Object.fromEntries(Object.entries(params)
        .filter(([name]) => name.startsWith('traits.'))
        .map(([name, value]) => [name.slice('traits.'.length), value]))
    const view = fullViewOf({ id: params.id, traits } as ServiceEvent)
    return view && { name: view.route, params: view.params }
}
