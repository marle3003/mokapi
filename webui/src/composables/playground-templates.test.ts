import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import type { Dashboard } from '@/types/dashboard'
import {
    defaultChoices,
    disabledReason,
    playgroundTemplates,
    renderTemplate,
    scriptLanguage,
    templateGroups,
    templateOptions,
    useTemplateOptions,
    type PlaygroundTemplate,
    type TemplateOptions,
    type TemplateSources,
} from './playground-templates'

// The golden files are the ones the acceptance suite runs (acceptance/playground_templates_test.go),
// written for the fixture APIs in the same folder. This file describes the same APIs.
const golden = import.meta.glob('../../../acceptance/playground-templates/*.ts', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

function goldenOf(id: string): string {
    return golden[`../../../acceptance/playground-templates/${id}.ts`]
}

const pet = { $ref: '#/components/schemas/Pet', type: 'object', required: ['id', 'name'], properties: { id: { type: 'integer', format: 'int64' }, name: { type: 'string' } } }
const error = { $ref: '#/components/schemas/Error', type: 'object', required: ['message'], properties: { message: { type: 'string' } } }

function response(statusCode: string, schema: object, example?: unknown) {
    return { statusCode, description: '', headers: [], contents: [{ type: 'application/json', schema, example }] }
}

function operation(method: string, path: string, operationId: string, responses: ReturnType<typeof response>[]): HttpOperation {
    return { method, path, operationId, responses } as unknown as HttpOperation
}

const petstore: HttpOperation[] = [
    operation('GET', '/pets', 'listPets', [response('200', { type: 'array', items: pet }), response('503', error, { message: 'Service unavailable' })]),
    operation('POST', '/pets', 'addPet', [response('201', pet), response('400', error)]),
    operation('GET', '/pets/{petId}', 'getPetById', [response('200', pet, { id: 1, name: 'Bello' }), response('404', error, { message: 'Pet not found' })]),
]

function service(name: string, items: string[]): Service {
    return { name, items: items.map(item => ({ name: item })) } as Service
}

const sources: TemplateSources = {
    http: [{ api: 'Petstore', operations: petstore }],
    kafka: [service('Pet Events', ['pets'])],
    mqtt: [service('Sensor Service', ['sensors/humidity'])],
    websocket: [service('Chat Service', ['/chat/{roomId}'])],
}

const options = templateOptions(sources)

function template(id: string): PlaygroundTemplate {
    const found = playgroundTemplates.find(t => t.id === id)
    if (!found) {
        throw new Error(`no template ${id}`)
    }
    return found
}

// the choices of the fixture, by the label of the option
const fixtureChoices: Record<string, Record<string, string>> = {
    'change-response': { operation: 'Petstore · GET /pets/{petId}' },
    'error-with-delay': { operation: 'Petstore · GET /pets' },
    'middleware': { api: 'Petstore' },
    'kafka-on-request': { operation: 'Petstore · POST /pets', topic: 'Pet Events · pets' },
    'mqtt-every': { topic: 'Sensor Service · sensors/humidity' },
    'websocket-answer': { channel: 'Chat Service · /chat/{roomId}' },
    'fake-schema': { operation: 'Petstore · GET /pets/{petId}' },
    'shared-state': { path: 'Petstore · /pets' },
}

describe('playgroundTemplates', () => {
    it('has the templates of the groups', () => {
        expect(templateGroups.map(g => [g.name, g.templates.map(t => t.title)])).toEqual([
            ['HTTP', ['Change the response (status, data)', 'Simulate an error with a delay', 'Middleware with use()']],
            ['Async protocols', ['Kafka message on an HTTP request', 'MQTT message every 10 s with every', 'WebSocket answer']],
            ['Data', ['fake() with a schema', 'Shared state between handlers']],
        ])
    })

    it('describes every template in one short sentence for the start page', () => {
        expect(playgroundTemplates.map(t => t.description)).toEqual([
            'Set status and data of one operation',
            'Answer late and with an error of the spec',
            'Run code for every request of an API',
            'Produce to a topic when a request arrives',
            'Publish on a schedule',
            'Answer every message of a channel with the same message',
            'Generate response data from a schema',
            'POST stores, GET returns it',
        ])
    })

    it('has a golden file and fixture choices for every template', () => {
        expect(playgroundTemplates.map(t => t.id).sort()).toEqual(Object.keys(fixtureChoices).sort())
        expect(Object.keys(golden)).toHaveLength(playgroundTemplates.length)
    })

    it.each(Object.keys(fixtureChoices))('renders %s like its golden file', (id) => {
        expect(renderTemplate(template(id), options, fixtureChoices[id], 'ts')).toBe(goldenOf(id))
    })

    it('proposes a file name with the extension of TypeScript', () => {
        expect(playgroundTemplates.map(t => t.fileName)).toEqual([
            'change-response.ts', 'error-with-delay.ts', 'middleware.ts', 'kafka-on-request.ts',
            'mqtt-every.ts', 'websocket-answer.ts', 'fake-schema.ts', 'shared-state.ts',
        ])
    })

    it.each(Object.keys(fixtureChoices))('renders %s as JavaScript without type annotations', (id) => {
        const script = renderTemplate(template(id), options, fixtureChoices[id], 'js')

        expect(script).not.toMatch(/\btype [A-Z]/)
        expect(script).not.toMatch(/: (HttpRequest|HttpResponse|WebsocketEventMessage|unknown)/)
        expect(script).toContain("from 'mokapi'")
    })

    it('renders the JavaScript of a template like the TypeScript of it, without the types', () => {
        const script = renderTemplate(template('shared-state'), options, fixtureChoices['shared-state'], 'js')

        expect(script).toContain('const pets = []')
        expect(script).toContain('.post(\'/pets\', (request, response) => {')
        expect(script.split('\n')[0]).toBe("import { app } from 'mokapi'")
    })
})

describe('options', () => {
    it('are labeled with the API and the operation, path or topic', () => {
        expect(options.httpOperation.map(o => o.label)).toEqual([
            'Petstore · GET /pets', 'Petstore · POST /pets', 'Petstore · GET /pets/{petId}',
        ])
        expect(options.httpApi.map(o => o.label)).toEqual(['Petstore'])
        expect(options.kafkaTopic.map(o => o.label)).toEqual(['Pet Events · pets'])
        expect(options.mqttTopic.map(o => o.label)).toEqual(['Sensor Service · sensors/humidity'])
        expect(options.websocketChannel.map(o => o.label)).toEqual(['Chat Service · /chat/{roomId}'])
    })

    it('offer an operation with a response schema for fake() only if it has one', () => {
        const noSchema = operation('GET', '/ping', 'ping', [{ statusCode: '204', description: '', headers: [], contents: [] } as never])

        const result = templateOptions({ ...sources, http: [{ api: 'Petstore', operations: [...petstore, noSchema] }] })

        expect(result.httpOperationWithSchema.map(o => o.label)).toEqual([
            'Petstore · GET /pets', 'Petstore · POST /pets', 'Petstore · GET /pets/{petId}',
        ])
        expect(result.httpOperation.map(o => o.label)).toContain('Petstore · GET /ping')
    })

    it('offer a path only if it has POST and GET', () => {
        expect(options.httpPathWithPostAndGet.map(o => o.label)).toEqual(['Petstore · /pets'])
    })

    it('have no HTTP options without operations', () => {
        const result = templateOptions({ ...sources, http: [{ api: 'Petstore', operations: [] }] })

        expect(result.httpOperation).toEqual([])
        expect(result.httpApi).toEqual([])
    })
})

describe('disabledReason', () => {
    const empty: TemplateOptions = templateOptions({ http: [], kafka: [], mqtt: [], websocket: [] })

    it.each([
        ['change-response', 'No HTTP API loaded'],
        ['middleware', 'No HTTP API loaded'],
        ['kafka-on-request', 'No HTTP API loaded'],
        ['mqtt-every', 'No MQTT API loaded'],
        ['websocket-answer', 'No WebSocket API loaded'],
        ['fake-schema', 'No HTTP operation with a response schema loaded'],
        ['shared-state', 'No HTTP path with POST and GET loaded'],
    ])('names what %s misses', (id, reason) => {
        expect(disabledReason(template(id), empty)).toBe(reason)
    })

    it('names the missing Kafka API of a template that has an HTTP API', () => {
        const withoutKafka = templateOptions({ ...sources, kafka: [] })

        expect(disabledReason(template('kafka-on-request'), withoutKafka)).toBe('No Kafka API loaded')
    })

    it('is empty for a template whose placeholders have options', () => {
        for (const t of playgroundTemplates) {
            expect(disabledReason(t, options)).toBeUndefined()
        }
    })
})

describe('placeholders', () => {
    it('are listed in the order of the template with their labels', () => {
        expect(template('kafka-on-request').placeholders).toEqual([
            { key: 'operation', kind: 'httpOperation', label: 'HTTP operation' },
            { key: 'topic', kind: 'kafkaTopic', label: 'Kafka topic' },
        ])
    })

    it('start with the first option', () => {
        expect(defaultChoices(template('kafka-on-request'), options)).toEqual({
            operation: 'Petstore · GET /pets', topic: 'Pet Events · pets',
        })
    })
})

describe('rendering', () => {
    const changeResponse = template('change-response')

    function render(op: HttpOperation, api = 'Petstore'): string {
        const result = templateOptions({ ...sources, http: [{ api, operations: [op] }] })
        return renderTemplate(changeResponse, result, defaultChoices(changeResponse, result), 'ts')
    }

    it('escapes quotes and backslashes of API names, operation ids and paths', () => {
        const script = render(operation('GET', "/it's\\here", "get'It", [response('200', pet)]), "Pet's \\ Store")

        expect(script).toContain(String.raw`app.api('Pet\'s \\ Store')`)
        expect(script).toContain(String.raw`.operation('get\'It',`)
    })

    it('registers an operation without id by method and path', () => {
        const script = render(operation('GET', "/it's", '', [response('200', pet)]))

        expect(script).toContain(String.raw`.get('/it\'s', (request: HttpRequest, response: HttpResponse) => {`)
    })

    it('answers the response with the highest code of the spec, with its example', () => {
        const script = render(operation('GET', '/a', 'a', [response('404', error, { message: 'gone' }), response('200', pet), response('default', error)]))

        expect(script).toContain('response.statusCode = 404')
        expect(script).toContain("message: 'gone'")
    })

    it('leaves the data to the user if the response has no example', () => {
        const script = render(operation('GET', '/a', 'a', [response('200', pet)]))

        expect(script).toContain('response.statusCode = 200')
        expect(script).not.toContain('response.data =')
    })

    it('uses 500 if the spec has no response with a code', () => {
        const script = render(operation('GET', '/a', 'a', [response('default', error)]))

        expect(script).toContain('response.statusCode = 500')
    })

    it('writes an array of objects in several lines', () => {
        const script = render(operation('GET', '/a', 'a', [response('200', pet, [{ id: 1 }])]))

        expect(script).toContain('response.data = [\n                {\n                    id: 1\n                }\n            ]')
    })

    it('refuses a choice that is not an option', () => {
        expect(() => renderTemplate(changeResponse, options, { operation: 'Zoo · GET /lions' }, 'ts')).toThrow('no option "Zoo · GET /lions"')
    })

    it('writes strings of the example with escaped quotes and keys that are no identifiers', () => {
        const script = render(operation('GET', '/a', 'a', [response('200', pet, { 'x-id': "it's", list: ['a', 1, null], empty: {} })]))

        expect(script).toContain(String.raw`'x-id': 'it\'s'`)
        expect(script).toContain("list: ['a', 1, null]")
        expect(script).toContain('empty: {}')
    })
})

describe('scriptLanguage', () => {
    it.each([['orders.ts', 'ts'], ['orders.js', 'js'], ['orders', 'js']])('is the language of %s', (name, language) => {
        expect(scriptLanguage(name)).toBe(language)
    })
})

describe('useTemplateOptions', () => {
    function fakeDashboard() {
        const httpServices = ref([{ name: 'Petstore' }] as Service[])
        const operations = ref<HttpOperation[] | null>(petstore)
        const requested: string[] = []
        const closed: string[] = []
        const dashboard = {
            getServices(type: ServiceType) {
                const services = {
                    http: httpServices,
                    kafka: ref(sources.kafka),
                    mqtt: ref(sources.mqtt),
                    websocket: ref(sources.websocket),
                }[type as 'http' | 'kafka' | 'mqtt' | 'websocket']
                return { services, isLoading: ref(false), close: () => closed.push(type) }
            },
            getHttpOperations(name: string) {
                requested.push(name)
                return { operations, isLoading: ref(false), refresh: () => {}, close: () => closed.push(`operations ${name}`) }
            },
        } as unknown as Dashboard
        return { dashboard, httpServices, operations, requested, closed }
    }

    it('collects the options of the loaded services', async () => {
        const { dashboard, requested } = fakeDashboard()

        const { options: result } = useTemplateOptions(dashboard)
        await nextTick()

        expect(result.value.httpOperation).toHaveLength(3)
        expect(result.value.kafkaTopic.map(o => o.label)).toEqual(['Pet Events · pets'])
        expect(requested).toEqual(['Petstore'])
    })

    it('has no HTTP options until the operations are loaded', async () => {
        const { dashboard, operations } = fakeDashboard()
        operations.value = null

        const { options: result } = useTemplateOptions(dashboard)
        await nextTick()

        expect(result.value.httpOperation).toEqual([])
        expect(result.value.kafkaTopic).toHaveLength(1)
    })

    it('loads the operations of an API that appears later, once', async () => {
        const { dashboard, httpServices, requested } = fakeDashboard()
        useTemplateOptions(dashboard)

        httpServices.value = [{ name: 'Petstore' }, { name: 'Zoo' }] as Service[]
        await nextTick()

        expect(requested).toEqual(['Petstore', 'Zoo'])
    })

    it('is loading while the operations are', () => {
        const { dashboard } = fakeDashboard()
        const loading = ref(true)
        const original = dashboard.getHttpOperations.bind(dashboard)
        dashboard.getHttpOperations = (name: string) => ({ ...original(name), isLoading: loading })

        const { isLoading } = useTemplateOptions(dashboard)
        expect(isLoading.value).toBe(true)
        loading.value = false

        expect(isLoading.value).toBe(false)
    })

    it('closes all requests', async () => {
        const { dashboard, closed } = fakeDashboard()
        const { close } = useTemplateOptions(dashboard)
        await nextTick()

        close()

        expect(closed.sort()).toEqual(['http', 'kafka', 'mqtt', 'operations Petstore', 'websocket'])
    })
})
