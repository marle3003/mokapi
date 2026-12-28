import { computed, shallowRef, watch } from 'vue'
import type { Dashboard, HttpOperationsResult } from '@/types/dashboard'
import { quote, registerHandler, type HandlerSource } from './http-override'

// The templates of the playground: scripts that run without changes for an API the user picks.
// Golden files in acceptance/playground-templates/ show the output for the fixture APIs, an
// acceptance suite runs them in Mokapi and the test of this file compares them with the output.

export type Language = 'ts' | 'js'

// What a placeholder of a template can point to
export interface PlaceholderTargets {
    httpOperation: { api: string, operation: HttpOperation }
    // an operation with a response schema
    httpOperationWithSchema: { api: string, operation: HttpOperation }
    httpApi: { api: string }
    httpPathWithPostAndGet: { api: string, path: string }
    kafkaTopic: { api: string, topic: string }
    mqttTopic: { api: string, topic: string }
    websocketChannel: { api: string, channel: string }
}

export type PlaceholderKind = keyof PlaceholderTargets

export interface Placeholder {
    key: string
    kind: PlaceholderKind
    label: string
}

// `label` is unique within the options of a kind and identifies the option in a choice
export interface TemplateOption<K extends PlaceholderKind = PlaceholderKind> {
    label: string
    target: PlaceholderTargets[K]
}

export type TemplateOptions = { [K in PlaceholderKind]: TemplateOption<K>[] }

// the choice of a user: the label of the picked option per placeholder key
export type Choices = Record<string, string>

export interface PlaygroundTemplate {
    id: string
    group: string
    title: string
    // one sentence for the start page
    description: string
    // proposal for the name of the new script, TypeScript
    fileName: string
    placeholders: Placeholder[]
    render(targets: Record<string, unknown>, language: Language): string
}

const separator = ' · '

const placeholderLabels: Record<PlaceholderKind, string> = {
    httpOperation: 'HTTP operation',
    httpOperationWithSchema: 'HTTP operation',
    httpApi: 'HTTP API',
    httpPathWithPostAndGet: 'HTTP path',
    kafkaTopic: 'Kafka topic',
    mqttTopic: 'MQTT topic',
    websocketChannel: 'WebSocket channel',
}

const missingOptions: Record<PlaceholderKind, string> = {
    httpOperation: 'No HTTP API loaded',
    httpOperationWithSchema: 'No HTTP operation with a response schema loaded',
    httpApi: 'No HTTP API loaded',
    httpPathWithPostAndGet: 'No HTTP path with POST and GET loaded',
    kafkaTopic: 'No Kafka API loaded',
    mqttTopic: 'No MQTT API loaded',
    websocketChannel: 'No WebSocket API loaded',
}

export function scriptLanguage(fileName: string): Language {
    return fileName.endsWith('.ts') ? 'ts' : 'js'
}

// Options: the loaded APIs

export interface TemplateSources {
    http: { api: string, operations: HttpOperation[] }[]
    // services of the list, their items are the topics and channels
    kafka: Service[]
    mqtt: Service[]
    websocket: Service[]
}

function itemOptions<K extends 'kafkaTopic' | 'mqttTopic' | 'websocketChannel'>(
    services: Service[], target: (api: string, name: string) => PlaceholderTargets[K],
): TemplateOption<K>[] {
    return services.flatMap(service => (service.items ?? []).map(item => ({
        label: service.name + separator + item.name,
        target: target(service.name, item.name),
    })))
}

function pathsWithPostAndGet(api: string, operations: HttpOperation[]): TemplateOption<'httpPathWithPostAndGet'>[] {
    const methodsOf = new Map<string, Set<string>>()
    for (const { path, method } of operations) {
        methodsOf.set(path, (methodsOf.get(path) ?? new Set()).add(method.toUpperCase()))
    }
    return [...methodsOf]
        .filter(([, methods]) => methods.has('POST') && methods.has('GET'))
        .map(([path]) => ({ label: api + separator + path, target: { api, path } }))
}

export function templateOptions(sources: TemplateSources): TemplateOptions {
    const operations = sources.http.flatMap(({ api, operations }) => operations.map(operation => ({
        label: `${api}${separator}${operation.method.toUpperCase()} ${operation.path}`,
        target: { api, operation },
    })))
    return {
        httpOperation: operations,
        httpOperationWithSchema: operations.filter(o => responseWithSchema(o.target.operation) !== undefined),
        httpApi: sources.http.filter(s => s.operations.length > 0).map(s => ({ label: s.api, target: { api: s.api } })),
        httpPathWithPostAndGet: sources.http.flatMap(s => pathsWithPostAndGet(s.api, s.operations)),
        kafkaTopic: itemOptions<'kafkaTopic'>(sources.kafka, (api, topic) => ({ api, topic })),
        mqttTopic: itemOptions<'mqttTopic'>(sources.mqtt, (api, topic) => ({ api, topic })),
        websocketChannel: itemOptions<'websocketChannel'>(sources.websocket, (api, channel) => ({ api, channel })),
    }
}

// The options of the services the dashboard has loaded: the same code for a live Mokapi and the
// demo. The operations of an HTTP API are requested once when the API appears.
export function useTemplateOptions(dashboard: Dashboard) {
    const http = dashboard.getServices('http')
    const kafka = dashboard.getServices('kafka')
    const mqtt = dashboard.getServices('mqtt')
    const websocket = dashboard.getServices('websocket')
    const operationsOf = shallowRef<{ api: string, result: HttpOperationsResult }[]>([])

    watch(http.services, services => {
        const missing = services.filter(s => !operationsOf.value.some(o => o.api === s.name))
        if (missing.length > 0) {
            operationsOf.value = [...operationsOf.value, ...missing.map(s => ({ api: s.name, result: dashboard.getHttpOperations(s.name) }))]
        }
    }, { immediate: true })

    const options = computed(() => templateOptions({
        http: http.services.value.map(s => ({
            api: s.name,
            operations: operationsOf.value.find(o => o.api === s.name)?.result.operations.value ?? [],
        })),
        kafka: kafka.services.value,
        mqtt: mqtt.services.value,
        websocket: websocket.services.value,
    }))
    const isLoading = computed(() => [http, kafka, mqtt, websocket].some(r => r.isLoading.value)
        || operationsOf.value.some(o => o.result.isLoading.value))

    function close() {
        [http, kafka, mqtt, websocket].forEach(r => r.close())
        operationsOf.value.forEach(o => o.result.close())
    }

    return { options, isLoading, close }
}

// Choices

// The reason a template can't be used with the loaded APIs, undefined if it can
export function disabledReason(template: PlaygroundTemplate, options: TemplateOptions): string | undefined {
    const missing = template.placeholders.find(p => options[p.kind].length === 0)
    return missing ? missingOptions[missing.kind] : undefined
}

// the first option of every placeholder
export function defaultChoices(template: PlaygroundTemplate, options: TemplateOptions): Choices {
    return Object.fromEntries(template.placeholders.map(p => [p.key, options[p.kind][0]?.label]).filter(([, label]) => label))
}

export function renderTemplate(template: PlaygroundTemplate, options: TemplateOptions, choices: Choices, language: Language): string {
    const targets = Object.fromEntries(template.placeholders.map(({ key, kind }) => {
        const option = options[kind].find(o => o.label === choices[key])
        if (!option) {
            throw new Error(`${template.id}: no option "${choices[key]}" for ${placeholderLabels[kind]}`)
        }
        return [key, option.target]
    }))
    return template.render(targets, language)
}

// Script building blocks

function importLine(from: string, names: string[], types: string[], language: Language): string {
    const all = language === 'ts' ? [...names, ...types.map(t => `type ${t}`)] : names
    return `import { ${all.join(', ')} } from '${from}'`
}

function httpParams(language: Language): string {
    return language === 'ts' ? '(request: HttpRequest, response: HttpResponse)' : '(request, response)'
}

function operationName({ method, path, operationId }: HttpOperation): string {
    return `${method.toUpperCase()} ${path}${operationId ? ` (${operationId})` : ''}`
}

function script(imports: string[], body: string[]): string {
    return [...imports, '', 'export default function() {', ...body, '}', ''].join('\n')
}

// `app.api('Petstore').http()` and the registrations that follow as its chain
function httpChain(api: string, registrations: string[]): string[] {
    return [`    app.api(${quote(api)}).http()`, ...registrations]
}

function httpHandler(language: Language, body: string[], async = false): HandlerSource {
    return { async, params: httpParams(language), body }
}

const httpImports = (language: Language, names = ['app']) => importLine('mokapi', names, ['HttpRequest', 'HttpResponse'], language)

// The response with the highest status code of the spec: an error if the spec has one
function highestResponse(operation: HttpOperation): HttpResponse | undefined {
    const coded = (operation.responses ?? []).filter(r => /^\d{3}$/.test(String(r.statusCode)))
    return coded.reduce<HttpResponse | undefined>((highest, r) => !highest || Number(r.statusCode) > Number(highest.statusCode) ? r : highest, undefined)
}

function statusOf(operation: HttpOperation): string {
    return String(highestResponse(operation)?.statusCode ?? 500)
}

// The first success response with a schema, else the first response with one
function responseWithSchema(operation: HttpOperation): { statusCode: string, schema: unknown } | undefined {
    const responses = operation.responses ?? []
    const success = responses.filter(r => String(r.statusCode).startsWith('2'))
    for (const response of [...success, ...responses]) {
        const content = (response.contents ?? []).find(c => c.schema)
        if (content) {
            return { statusCode: String(response.statusCode), schema: content.schema }
        }
    }
}

const identifier = /^[A-Za-z_$][\w$]*$/

// A JavaScript literal of a JSON value, formatted over several lines. Objects and arrays of
// objects are indented, an array of plain values stays in one line.
function literal(value: unknown, depth = 0): string {
    const pad = '    '.repeat(depth + 1)
    const end = '    '.repeat(depth)
    if (typeof value === 'string') {
        return quote(value)
    }
    if (Array.isArray(value)) {
        if (value.every(v => v === null || typeof v !== 'object')) {
            return `[${value.map(v => literal(v)).join(', ')}]`
        }
        return `[\n${value.map(v => pad + literal(v, depth + 1)).join(',\n')}\n${end}]`
    }
    if (value !== null && typeof value === 'object') {
        const entries = Object.entries(value).filter(([, v]) => v !== undefined)
        if (entries.length === 0) {
            return '{}'
        }
        const members = entries.map(([k, v]) => `${pad}${identifier.test(k) ? k : quote(k)}: ${literal(v, depth + 1)}`)
        return `{\n${members.join(',\n')}\n${end}}`
    }
    return String(value)
}

// `prefix` and the lines of the literal, the first line continues the prefix
function assignment(prefix: string, value: unknown, suffix = ''): string[] {
    return `${prefix}${literal(value)}${suffix}`.split('\n')
}

// Templates

// the import lines and the statements of the default function
interface ScriptParts {
    imports: string[]
    body: string[]
}

type Targets<P extends Record<string, PlaceholderKind>> = { [K in keyof P]: PlaceholderTargets[P[K]] }

function defineTemplate<P extends Record<string, PlaceholderKind>>(definition: {
    id: string
    group: string
    title: string
    description: string
    placeholders: P
    render(targets: Targets<P>, language: Language): ScriptParts
}): PlaygroundTemplate {
    const { id, group, title, description, placeholders, render } = definition
    return {
        id,
        group,
        title,
        description,
        fileName: `${id}.ts`,
        placeholders: Object.entries(placeholders).map(([key, kind]) => ({ key, kind, label: placeholderLabels[kind] })),
        render: (targets, language) => {
            const { imports, body } = render(targets as Targets<P>, language)
            return script(imports, body)
        },
    }
}

const changeResponse = defineTemplate({
    id: 'change-response',
    group: 'HTTP',
    title: 'Change the response (status, data)',
    description: 'Set status and data of one operation',
    placeholders: { operation: 'httpOperation' },
    render({ operation: { api, operation } }, language) {
        const response = highestResponse(operation)
        const example = response?.contents?.find(c => c.example !== undefined)?.example
        const status = statusOf(operation)
        const what = example === undefined
            ? `return the response ${status} of the spec. Set response.data to change the content.`
            : `return the response ${status} of the spec with its example.`
        const data = example === undefined ? [] : assignment('response.data = ', example)
        return {
            imports: [httpImports(language)],
            body: [
                `    // ${operationName(operation)}: ${what}`,
                ...httpChain(api, registerHandler(operation, httpHandler(language, [`response.statusCode = ${status}`, ...data]))),
            ],
        }
    },
})

const errorWithDelay = defineTemplate({
    id: 'error-with-delay',
    group: 'HTTP',
    title: 'Simulate an error with a delay',
    description: 'Answer late and with an error of the spec',
    placeholders: { operation: 'httpOperation' },
    render({ operation: { api, operation } }, language) {
        const delay = 1000
        const status = statusOf(operation)
        return {
            imports: [httpImports(language, ['app', 'delay'])],
            body: [
                `    // ${operationName(operation)}: answer with the response ${status} of the spec after ${delay} ms.`,
                ...httpChain(api, registerHandler(operation, httpHandler(language, [`await delay(${delay})`, `response.rebuild(${status})`], true))),
            ],
        }
    },
})

const middleware = defineTemplate({
    id: 'middleware',
    group: 'HTTP',
    title: 'Middleware with use()',
    description: 'Run code for every request of an API',
    placeholders: { api: 'httpApi' },
    render({ api: { api } }, language) {
        const handler = httpHandler(language, ['console.log(`${request.method} ${request.url.path}`)', "response.headers['X-Handled-By'] = 'Mokapi'"])
        return {
            imports: [httpImports(language)],
            body: [`    // This middleware runs for every request of ${api}.`, ...httpChain(api, registerHandler(undefined, handler))],
        }
    },
})

const kafkaOnRequest = defineTemplate({
    id: 'kafka-on-request',
    group: 'Async protocols',
    title: 'Kafka message on an HTTP request',
    description: 'Produce to a topic when a request arrives',
    placeholders: { operation: 'httpOperation', topic: 'kafkaTopic' },
    render({ operation: { api, operation }, topic }, language) {
        return {
            imports: [httpImports(language)],
            body: [
                `    // ${operationName(operation)} produces a message to the topic ${topic.topic} of ${topic.api}.`,
                ...httpChain(api, registerHandler(operation, httpHandler(language, [
                    '// Without data, Mokapi generates a message that is valid for the topic.',
                    `app.api(${quote(topic.api)}).kafka().produce(${quote(topic.topic)}, {})`,
                ]))),
            ],
        }
    },
})

const mqttEvery = defineTemplate({
    id: 'mqtt-every',
    group: 'Async protocols',
    title: 'MQTT message every 10 s with every',
    description: 'Publish on a schedule',
    placeholders: { topic: 'mqttTopic' },
    render({ topic }) {
        return {
            imports: ["import { app, every } from 'mokapi'"],
            body: [
                `    // Publishes a message to ${topic.topic} of ${topic.api} every 10 seconds.`,
                "    every('10s', () => {",
                '        // Without data, Mokapi generates a message that is valid for the topic.',
                `        app.api(${quote(topic.api)}).mqtt().publish(${quote(topic.topic)}, {})`,
                '    })',
            ],
        }
    },
})

const websocketAnswer = defineTemplate({
    id: 'websocket-answer',
    group: 'Async protocols',
    title: 'WebSocket answer',
    description: 'Answer every message of a channel with the same message',
    placeholders: { channel: 'websocketChannel' },
    render({ channel }, language) {
        const params = language === 'ts' ? '(event: WebsocketEventMessage)' : '(event)'
        return {
            imports: [importLine('mokapi', ['app'], ['WebsocketEventMessage'], language)],
            body: [
                `    // Answers every message on ${channel.channel} of ${channel.api} with the same message.`,
                `    app.api(${quote(channel.api)}).websocket().channel(${quote(channel.channel)})`,
                `        .message(${params} => {`,
                '            event.reply(event.message)',
                '        })',
            ],
        }
    },
})

const fakeSchema = defineTemplate({
    id: 'fake-schema',
    group: 'Data',
    title: 'fake() with a schema',
    description: 'Generate response data from a schema',
    placeholders: { operation: 'httpOperationWithSchema' },
    render({ operation: { api, operation } }, language) {
        const { statusCode, schema } = responseWithSchema(operation) ?? {}
        return {
            imports: [httpImports(language), "import { fake } from 'mokapi/faker'"],
            body: [
                `    // ${operationName(operation)}: response.data is generated from the schema of the response ${statusCode}.`,
                ...httpChain(api, registerHandler(operation, httpHandler(language, assignment('response.data = fake(', schema, ')')))),
            ],
        }
    },
})

const sharedState = defineTemplate({
    id: 'shared-state',
    group: 'Data',
    title: 'Shared state between handlers',
    description: 'POST stores, GET returns it',
    placeholders: { path: 'httpPathWithPostAndGet' },
    render({ path: { api, path } }, language) {
        const list = language === 'ts' ? 'const pets: unknown[] = []' : 'const pets = []'
        const post = registerHandler({ method: 'POST', path }, httpHandler(language, ['pets.push(request.body)', 'response.data = request.body']))
        const get = registerHandler({ method: 'GET', path }, httpHandler(language, ['response.data = pets']))
        return {
            imports: [httpImports(language)],
            body: [
                `    // POST ${path} stores what it receives and GET ${path} returns it. Both handlers share the list.`,
                `    ${list}`,
                ...httpChain(api, [...post, ...get]),
            ],
        }
    },
})

export const playgroundTemplates: PlaygroundTemplate[] = [
    changeResponse, errorWithDelay, middleware,
    kafkaOnRequest, mqttEvery, websocketAnswer,
    fakeSchema, sharedState,
]

export const templateGroups: { name: string, templates: PlaygroundTemplate[] }[] = [...new Set(playgroundTemplates.map(t => t.group))]
    .map(name => ({ name, templates: playgroundTemplates.filter(t => t.group === name) }))
