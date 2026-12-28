// The answers of GET /api/system/memory and GET /api/system/config for the System view, in the form of the real API
// (runtime/runtime_memory.go, runtime/index.go, runtime/monitor/memory.go, api/startup_report.go). A value that Mokapi
// can't tell is missing, never null. Sizes are bytes.
//
// No import of `mokapi` here: the mock script (dashboard.ts) and Vitest (src/test-support/system-dashboard-api.ts) read it.
// Each case has a name that a test selects it with, the first of each list is what the mock dashboard API answers.

const KB = 1024
const MB = KB * KB
const GB = MB * KB

type Store = { kind: string, name?: string, events: number, max: number, bytes: number }
type Size = { size: number, streamSize?: number, sizeFrom: { entry: string, key?: string, source?: string, name?: string } }
type Group = Size & { type: string, name?: string, stores: Store[] }

const defaultSize: Size = {
    size: 500,
    streamSize: 1000,
    sizeFrom: { entry: 'default', key: 'event.store.default.size', source: 'env', name: 'MOKAPI_EVENT_STORE_DEFAULT_SIZE' },
}

// A store as the table of a test reads it: name, events, average size of an event in KB and the kind (path if missing).
// Its maximum is the size of the API, the stream size for a stream.
type Def = [name: string | undefined, events: number, avgKB: number, kind?: string]

function usage([name, events, avgKB, kind = 'path']: Def, size: Size): Store {
    return {
        kind,
        ...(name === undefined ? {} : { name }),
        events,
        max: kind === 'stream' ? size.streamSize ?? defaultSize.streamSize! : size.size,
        bytes: Math.round(events * avgKB * KB),
    }
}

// An API with the default size, or with an entry of its own (`size`). Only HTTP has a stream size.
function api(type: string, name: string, defs: Def[], own?: number): Group {
    const size: Size = own
        ? { size: own, ...(type === 'http' ? { streamSize: defaultSize.streamSize } : {}), sizeFrom: { entry: 'api', key: `event.store.${name}.size`, source: 'file' } }
        : { size: defaultSize.size, ...(type === 'http' ? { streamSize: defaultSize.streamSize } : {}), sizeFrom: defaultSize.sizeFrom }
    return { type, name, ...size, stores: defs.map(d => usage(d, size)) }
}

// The stores without an API belong to the default size, which has no stream size there.
function withoutApi(type: string, defs: Def[], name?: string): Group {
    const size: Size = { size: defaultSize.size, sizeFrom: defaultSize.sizeFrom }
    return { type, ...(name === undefined ? {} : { name }), ...size, stores: defs.map(d => usage(d, size)) }
}

const petstore = () => api('http', 'Swagger Petstore', [
    ['/pet/findByStatus', 210, 420], ['/store/inventory', 40, 700], ['/pet/{petId}', 160, 90], ['/user/createWithList', 12, 1130],
    ['/pet', 90, 60], ['/pet/findByTags', 18, 85], ['newPet', 9, 22, 'webhook'], [undefined, 3, 2, 'none'],
    // six paths without events
    ['/pet/{petId}/uploadImage', 0, 0], ['/store/order', 0, 0], ['/store/order/{orderId}', 0, 0], ['/user', 0, 0], ['/user/login', 0, 0], ['/user/logout', 0, 0],
])

// Two APIs of different protocols with the same name
const ordersHttp = () => api('http', 'Orders', [['/orders', 36, 12], ['/orders/{id}', 8, 5], ['/orders/{id}/items', 0, 0]])
const ordersKafka = () => api('kafka', 'Orders', [
    ['shop.orders', 500, 14, 'topic'], ['shop.payments.authorization-requested.v2', 312, 9, 'topic'],
    ['shop.shipments', 0, 0, 'topic'], ['shop.orders.dead-letter', 0, 0, 'topic'],
])

// An own size, a path with a very long name, and the stream messages of a path as a store of their own
const crm = () => api('http', 'CRM API', [
    ['/api/v2/customer-relationship-management/accounts/{accountId}/contacts', 74, 31], ['/events', 2, 4], ['/events', 640, 0.8, 'stream'],
    ['/invoices/{invoiceId}', 0, 0], ['/subscriptions', 0, 0],
], 200)

const sensors = () => api('mqtt', 'Temperature Sensors', [['sensors/{deviceId}/measurement', 500, 0.6, 'topic'], ['sensors/{deviceId}/status', 41, 0.2, 'topic']])
const mail = () => api('mail', 'Mail Testserver', [[undefined, 5, 310, 'none']], 50)
const chat = () => api('websocket', 'Chat', [['/chats/{room}', 9, 0.4, 'channel']])

// More than 20 paths with events (the table cuts it at 20) and a long name that wraps
const warehouse = () => api('http', 'Warehouse Management API v7 (internal, partner and public endpoints)',
    Array.from({ length: 24 }, (_, i): Def => [`/warehouses/{warehouseId}/zones/${i + 1}/stock`, 3 + (i * 7) % 40, 1 + (i * 3) % 25]))

const withoutApis = (logEvents = 500) => [
    withoutApi('log', [[undefined, logEvents, 0.3, 'none']]),
    withoutApi('job', [['stock sync', 61, 1.1, 'job']], 'stock sync'),
    withoutApi('job', [['nightly report', 3, 2, 'job']], 'nightly report'),
    withoutApi('httpClient', [[undefined, 14, 6, 'none']]),
    // events without an API: the name of the store is its namespace
    withoutApi('other', [['http', 0, 0, 'none']]),
]

const apis = () => [petstore(), ordersKafka(), crm(), sensors(), mail(), chat(), ordersHttp(), warehouse()]

const eventBytes = (groups: Group[]) => groups.reduce((sum, g) => sum + g.stores.reduce((s, store) => s + store.bytes, 0), 0)

// The heap is the estimate of the event stores and the rest (specs, scripts, Kafka records, search index, Go itself)
function memory(groups: Group[], options: { limit?: number, container?: boolean, goMemoryLimit?: number } = {}) {
    const { limit = 512 * MB, container = true, goMemoryLimit } = options
    const heap = eventBytes(groups) + 62 * MB
    const system = heap + 41 * MB
    return {
        go: { heap, system, ...(goMemoryLimit ? { memoryLimit: goMemoryLimit } : {}) },
        ...(container ? { container: { usage: system + 23 * MB, ...(limit ? { limit } : {}) } } : {}),
        eventStores: { default: defaultSize, groups },
    }
}

const ready = { state: 'ready', location: '/tmp/mokapi/index', inMemory: false, documents: 1284, bytes: 18 * MB }

// All cases of the memory without its search index
const memoryCases = {
    // the event stores grow above the limit of 512 MB
    warning: () => memory([...apis(), ...withoutApis()], { goMemoryLimit: 450 * MB }),
    // the same stores fit into a limit of 4 GB
    fits: () => memory([...apis(), ...withoutApis()], { limit: 4 * GB, goMemoryLimit: 450 * MB }),
    noLimit: () => memory([...apis(), ...withoutApis()], { limit: 0 }),
    // macOS, Windows: no container
    noContainer: () => memory([...apis(), ...withoutApis()], { container: false }),
    // no event yet, only Mokapi's own log
    noEvents: () => memory([...apis(), ...withoutApis()].map(emptied)),
    noApi: () => memory(withoutApis().map(emptied)),
    manyApis: () => memory([...apis(), ...generatedApis(), ...withoutApis()]),
}

// The events are gone, the stores stay (a path without a request). The log keeps its lines.
function emptied(group: Group): Group {
    return group.type === 'log' ? group : { ...group, stores: group.stores.map(s => ({ ...s, events: 0, bytes: 0 })) }
}

// 42 more APIs with long names, some of their stores without events
function generatedApis() {
    const titles = ['Customer Relationship Management', 'Invoice Adjustment', 'Subscription Renewal Preview', 'Warehouse']
    return Array.from({ length: 42 }, (_, n) => {
        const i = n + 1
        const kafka = i % 5 === 0
        const name = `${titles[i % 4]} API v${i}${i % 4 === 2 ? ' (internal, partner and public endpoints)' : ''}`
        const stores = Array.from({ length: 3 + i % 30 }, (_, j): Def => [
            kafka ? `crm.v${i}.events-${j + 1}` : `/api/v${i}/resources/{id}/part-${j + 1}`,
            j % 3 ? 0 : (i * 7 + j * 13) % 90,
            (i * 3 + j) % 25 + 1,
            kafka ? 'topic' : 'path',
        ])
        return api(kafka ? 'kafka' : 'http', name, stores)
    })
}

// The search index in each of its states
const searchIndexCases = {
    ready: () => ({ ...ready }),
    // an index in memory has no location and no size on disk
    inMemory: () => ({ state: 'ready', inMemory: true, documents: 1284 }),
    // the numbers follow when it is ready
    building: () => ({ state: 'building', location: ready.location, inMemory: false }),
    off: () => ({ state: 'off', inMemory: false }),
    failed: () => ({ state: 'failed', reason: 'open /var/index: permission denied', location: '/var/index', inMemory: false }),
}

// Names for a test: the case of the memory and the state of the index
export type MemoryCase = keyof typeof memoryCases
export type SearchIndexCase = keyof typeof searchIndexCases

export function systemMemory(memoryCase: MemoryCase = 'warning', indexCase: SearchIndexCase = 'ready') {
    return { ...memoryCases[memoryCase](), searchIndex: searchIndexCases[indexCase]() }
}

export const memoryCaseNames = Object.keys(memoryCases) as MemoryCase[]
export const searchIndexCaseNames = Object.keys(searchIndexCases) as SearchIndexCase[]

// ---------------------------------------------------------------------------------------------------------------------

const masked = '••••••'

type Value = { key: string, value: string, secret?: boolean, source: string, name?: string, replaces?: { source: string, name?: string, value: string }[] }

// Set by every source, one that replaces others, secrets that are masked fully and partly, a path that stays visible,
// a value that was set to nothing, and the positional arguments.
const setValues: Value[] = [
    { key: 'api.port', value: '8090', source: 'file' },
    { key: 'api.search.enabled', value: 'true', source: 'env', name: 'MOKAPI_API_SEARCH_ENABLED' },
    { key: 'api.search.indexPath', value: '', source: 'env', name: 'MOKAPI_API_SEARCH_INDEXPATH' },
    { key: 'certificates.static[0].cert', value: '/etc/mokapi/tls/server.crt', source: 'file' },
    { key: 'certificates.static[0].key', value: masked, secret: true, source: 'file' },
    { key: 'configs[0]', value: '1 inline config, 2.4 KB', source: 'cli', name: '--config' },
    { key: 'event.store.CRM API.size', value: '200', source: 'file' },
    {
        key: 'event.store.default.size', value: '500', source: 'env', name: 'MOKAPI_EVENT_STORE_DEFAULT_SIZE',
        replaces: [{ source: 'file', value: '100' }],
    },
    { key: 'event.store.Mail Testserver.size', value: '50', source: 'file' },
    { key: 'log.format', value: 'json', source: 'env', name: 'MOKAPI_LOG_FORMAT' },
    {
        key: 'log.level', value: 'debug', source: 'cli', name: '--log-level',
        replaces: [{ source: 'env', name: 'MOKAPI_LOG_LEVEL', value: 'warn' }, { source: 'file', value: 'info' }],
    },
    { key: 'providers.file.filenames[0]', value: '/mocks', source: 'cli', name: '--providers-file-filename' },
    { key: 'providers.file.filenames[1]', value: './petstore.yaml', source: 'arg' },
    { key: 'providers.git.repositories[0].auth.github.privateKey', value: '/run/secrets/github-app.pem', source: 'file' },
    { key: 'providers.git.repositories[0].url', value: `https://github.com/acme/api-specs.git?ref=${masked}`, secret: true, source: 'file' },
    { key: 'providers.http.proxy', value: 'http://proxy.internal.example.com:3128', source: 'env', name: 'MOKAPI_PROVIDERS_HTTP_PROXY' },
    { key: 'providers.http.urls[0]', value: `https://specs.example.com/openapi.json?token=${masked}`, secret: true, source: 'arg' },
    {
        key: 'rootCaKey', value: masked, secret: true, source: 'env', name: 'MOKAPI_ROOT_CA_KEY',
        replaces: [{ source: 'file', value: masked }],
    },
]

// An empty default is not listed
const defaultValues: Value[] = [
    ['api.dashboard', 'true'], ['api.path', '/'], ['api.search.inMemory', 'false'], ['data-gen.optionalProperties', '0.85'],
    ['event.store.default.streamSize', '1000'], ['providers.git.pullInterval', '3m'], ['providers.http.pollInterval', '3m'],
    ['providers.http.pollTimeout', '5s'], ['providers.http.tlsSkipVerify', 'false'],
].map(([key, value]) => ({ key, value, source: 'default' }))

const searched = [
    '/app/mokapi.yaml', '/app/mokapi.yml', '/app/mokapi.json', '/etc/mokapi/mokapi.yaml', '/etc/mokapi/mokapi.yml', '/etc/mokapi/mokapi.json',
]

// The values by key, then the defaults by key
const byKey = (a: Value, b: Value) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0)
const report = (values: Value[]) => [...values.sort(byKey), ...defaultValues]

const startupCases = {
    // all sources, a config file
    values: () => ({ configFile: '/etc/mokapi/mokapi.yaml', values: report([...setValues]) }),
    // no config file: its group is left out, the other sources stay
    noConfigFile: () => ({ searched, values: report(setValues.filter(v => v.source !== 'file').map(withoutReplacedFile)) }),
    // nothing set: only the defaults
    nothingSet: () => ({ searched, values: report([]) }),
}

function withoutReplacedFile(value: Value): Value {
    const { replaces, ...rest } = value
    const kept = replaces?.filter(r => r.source !== 'file')
    return kept?.length ? { ...rest, replaces: kept } : rest
}

export type StartupCase = keyof typeof startupCases

export function systemConfig(startupCase: StartupCase = 'values') {
    return startupCases[startupCase]()
}

export const startupCaseNames = Object.keys(startupCases) as StartupCase[]
