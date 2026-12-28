import { app, sleep, type HttpResponse } from 'mokapi'
import { get, post, fetch } from 'mokapi/http'
import { clusters as kafkaClusters } from './kafka'
import { apps as httpServices, eventsById as httpEventsById } from './http'
import { services as mailServices } from './mail'
import { servers as ldapServers } from './ldap'
import { clusters as mqttClusters } from './mqtt'
import { services as websocketServices } from './websocket'
import { sum, max } from './metrics'
import { describeConfig, getInfo } from './helpers'
import { configFiles } from './configs'
import { jobList } from './jobs'
import { events as playgroundEvents } from './playground'
import { systemConfig, systemMemory } from './system'
import { events, configs } from './dashboard-data'
import { logEntries } from './logs'
import { tree as fakerTree, explain, fakeOfNode } from './faker'
import { match, pageOfEvents, type Query } from '../../lib/events'

export default async function() {
    const apiBaseUrl = `http://localhost:8091/mokapi`
    const { version, buildTime } = get(`${apiBaseUrl}/api/info`).json()

    app.http()
        .use((_, res) => {
            res.headers["Access-Control-Allow-Methods"] = "*"
            res.headers["Access-Control-Allow-Headers"] = "*"
            res.headers["Access-Control-Allow-Origin"] = "*"
            res.headers['Mokapi-Version'] = version
            res.headers['Mokapi-Build-Time'] = buildTime
        })
        .operation('info', (_, res) => {
            res.data = { 
                version: "0.11.0", 
                activeServices: ["http", "kafka", "ldap", "mail", "mqtt", "websocket"],
                search: { enabled: true },
                playground: { enabled: false }
            }
        })
        .operation('services', (req, res) => {
            res.data = getServices(req.query['type'])
        })
        .operation('events', (req, res) => {
            const page = req.query['page'] ? parseInt(req.query['page']) : 1
            const size = req.query['size'] ? parseInt(req.query['size']) : 25

            const order = req.query['order'] === 'oldest' ? 'oldest' : 'newest'

            const failed = req.query['failed']
            if (failed && failed !== 'true' && failed !== 'false') {
                badRequest(res, "invalid query parameter 'failed'")
                return
            }

            const { items, total } = pageOfEvents(events.filter(x => match(x, query(req.query))), { page, size, order })
            res.data = { items, page, size, total }
        })
        .operation('event', (req, res) => {
            const event = [...events, ...httpEventsById, ...playgroundEvents, ...logEntries].find(x => x.id === req.path['id'])
            if (!event){
                res.rebuild(404)
                return
            }
            res.data = event
        })
        .operation('example', (req, res) => {
            const resp = post(`${apiBaseUrl}/api/schema/example`, req.body)
            res.statusCode = resp.statusCode
            res.headers = resp.headers
            res.body = resp.body
        })
        .operation('validate', (req, res) => {
            sleep(1000)
            let url = `${apiBaseUrl}/api/schema/validate`
            if (req.query['outputFormat']) {
                url += '?outputFormat=' + req.query['outputFormat']
            }
            const resp = post(url, req.body)
            res.statusCode = resp.statusCode
            res.headers = resp.headers
            res.body = resp.body
            res.data = null
        })
        .operation('fakerTree', (_, res) => {
            res.data = fakerTree
        })
        .operation('fakerFake', (req, res) => {
            const result = explain(req.body?.path, req.body?.schema)
            if (result.error) {
                badRequest(res, result.error)
                return
            }
            res.data = result
        })
        .operation('fakerNodeFake', (req, res) => {
            const result = fakeOfNode(req.query['path'])
            if (!result.found) {
                res.rebuild(404)
                return
            }
            if (result.error) {
                badRequest(res, result.error)
                return
            }
            res.data = result.value
        })
        .operation('jobs', (req, res) => {
            res.data = jobList
        })
        .operation('systemMemory', (_, res) => {
            res.data = systemMemory()
        })
        .operation('systemConfig', (_, res) => {
            res.data = systemConfig()
        })
        .operation('configs', (req, res) => {
            res.data = listedConfigs.map(describeConfig)
        })
        .operation('config', (req, res) => {
            const config = listedConfigs.find(x => x.id === req.path.id)
            if (!config) {
                res.rebuild(404)
                return
            }
            res.data = describeConfig(config)
        })
        .operation('configData', (req, res) => {
            const config = configData[req.path.id]
            if (!config) {
                res.rebuild(404)
                return
            }
            // the bytes of the file, as data they would be encoded according to their content type
            res.data = null
            res.body = config.data
            // added, so the headers of all answers stay, such as the one for CORS
            Object.assign(res.headers, config.headers)
        })

    for (const config of listedConfigs) {
        // the content of a file of a service is the answer of the service
        const service = config.data.startsWith('http://localhost:8090') ? await fetch(config.data) : undefined
        configData[config.id] = {
            data: service ? service.body : config.data,
            headers: {
                'Content-Disposition': `inline; filename="${config.filename}"`,
                // the spec allows any content type ('*'): without it, Mokapi picks one and may encode the content as XML
                'Content-Type': service ? service.headers['Content-Type']?.[0] ?? 'application/octet-stream' : contentType(config.filename)
            }
        }
    }
}

const listedConfigs = [...configs, ...configFiles]

const configData: Record<string, { data: string, headers: Record<string, string> }> = {}


// like Mokapi, which takes it from the extension
function contentType(filename: string) {
    return filename.endsWith('.json') ? 'application/json' : 'text/plain'
}

// The generator reports its errors as text.
function badRequest(res: HttpResponse, message: string) {
    res.statusCode = 400
    res.headers['Content-Type'] = 'text/plain'
    res.body = message
}

function getServices(type: string) {
    const services = []
    if (!type || type === 'http') {
        services.push(...httpServices.map(x => {
            return {
                ...getInfo(x, 'http'),
                items: getHttpItems(x),
                ...(x.webhooks ? { webhooks: getHttpWebhookItems(x) } : {}),
                metrics: {
                    requests_total: sum('http_requests_total', { name: 'service', value: x.name }),
                    requests_errors_total: sum('http_requests_errors_total', { name: 'service', value: x.name }),
                    request_timestamp: max('http_request_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }
    if (!type || type === 'kafka') {
        services.push(...kafkaClusters.map(x => {
            return {
                ...getInfo(x, 'kafka'),
                items: getChannelItems(x.topics),
                metrics: {
                    messages_total: sum('kafka_messages_total', { name: 'service', value: x.name }),
                    message_timestamp: max('kafka_message_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }
    if (!type || type === 'mail') {
        services.push(...mailServices.map(x => {
            return {
                ...getInfo(x, 'mail'),
                items: x.mailboxes.map(m => ({ name: m.name })),
                metrics: {
                    mails_total: sum('mail_mails_total', { name: 'service', value: x.name }),
                    mail_timestamp: max('mail_mail_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }
    if (!type || type === 'ldap') {
        services.push(...ldapServers.map(x => {
            return {
                ...getInfo(x, 'ldap'),
                metrics: {
                    requests_total: sum('ldap_requests_total', { name: 'service', value: x.name }),
                    request_timestamp: max('ldap_request_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }
    if (!type || type === 'mqtt') {
        services.push(...mqttClusters.map(x => {
            return {
                ...getInfo(x, 'mqtt'),
                items: getChannelItems(x.topics),
                metrics: {
                    messages_total: sum('mqtt_messages_total', { name: 'service', value: x.name }),
                    message_timestamp: max('mqtt_message_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }
    if (!type || type === 'websocket') {
        services.push(...websocketServices.map(x => {
            return {
                ...getInfo(x, 'websocket'),
                items: getChannelItems(x.channels),
                metrics: {
                    messages_total: sum('websocket_messages_total', { name: 'service', value: x.name }),
                    messages_error_total: sum('websocket_messages_error_total', { name: 'service', value: x.name }),
                    message_timestamp: max('websocket_message_timestamp', { name: 'service', value: x.name })
                }
            }
        }))
    }

    return services
}

// The real API sorts items by name; the mock keeps the order of the mock data
// so that tests can prove sorting in the dashboard.
function getHttpItems(service: (typeof httpServices)[number]) {
    return service.paths.flatMap(p => p.operations.map(o => ({
        name: p.path,
        method: o.method,
        ...('tags' in o && o.tags ? { tags: o.tags } : {})
    })))
}

function getHttpWebhookItems(service: (typeof httpServices)[number]) {
    return (service.webhooks ?? []).flatMap(w => w.operations.map(o => ({
        name: w.name,
        method: o.method
    })))
}

function getChannelItems(channels: { name: string, tags?: { name: string }[] }[]) {
    return channels.map(c => ({
        name: c.name,
        ...(c.tags ? { tags: c.tags.map(t => t.name) } : {})
    }))
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- nested query parameters are free-form, shape depends on the request
function query(q: Record<string, any>): Query {
    // a query without traits (the Timeline) asks for the events of all namespaces
    const result: Query = { labels: Object.entries(q.traits ?? {}).flatMap(([name, value]) => traitLabels(name, value)) }

    if (q.failed) {
        result.failed = q.failed === 'true'
    }

    if (q.http) {
        result.http = {
            url: q.http.url,
            statusCode: q.http.statusCode,
            clientIP: q.http.clientIP
        }

        if (q.http.webhook) {
            result.http.webhook = q.http.webhook === 'true'
        }

        if (q.http.stream) {
            result.http.stream = q.http.stream === 'true'
        }

        if (q.http.method) {
            result.http.methods = q.http.method.split(',')
        }
        if (q.http.requestHeader) {
            result.http.requestHeaders = []
            for (const h of q.http.requestHeader) {
                result.http.requestHeaders.push(splitHeaderFilter(h))
            }
        }
        if (q.http.responseHeader) {
            result.http.responseHeaders = []
            for (const h of q.http.responseHeader) {
                result.http.responseHeaders.push(splitHeaderFilter(h))
            }
        }
    }

    return result
}

// A repeated trait (e.g. several APIs) arrives as a list, an empty value doesn't filter. A single
// value stays whole, also with a comma (like the Go API).
function traitLabels(name: string, value: unknown): Query['labels'] {
    const values = typeof value === 'string' ? [value] : Array.from(value as string[])
    return values.filter(x => x !== '').map(x => ({ name, value: x }))
}

// splits at the first colon only, the value may contain more colons (like the Go API)
function splitHeaderFilter(filter: string): { name: string, value: string } {
    const colon = filter.indexOf(':')
    return colon < 0 ? { name: filter, value: '' } : { name: filter.slice(0, colon), value: filter.slice(colon + 1) }
}
