import { app, type HttpRequest, type HttpResponse } from 'mokapi'
import { metrics, sum, max} from './metrics'
import { streamFormat } from '../../lib/http-stream'
import { configs as kafkaConfigs } from './kafka'
import { config as jobConfigs } from './jobs'
import { describeConfig } from './helpers'
import { serviceFiles } from './service-files'

export default function () {
    app.http()
        .operation('serviceHttp', (req, res) => {
            const name = req.path['name']
            const service = apps.find(x => x.name === name)
            if (!service) {
                res.rebuild(404)
            } else  {
                res.data = {
                    name: service.name,
                    description: service.description,
                    version: service.version,
                    ...service.contact ? { contact: service.contact } : {},
                    servers: service.servers,
                    ...('configs' in service && service.configs ? { configs: service.configs.map(describeConfig) } : {}),
                    ...('tags' in service ? { tags: service.tags } : {}),
                    ...(service.webhooks ? { webhooks: service.webhooks.map(w => ({
                        name: w.name,
                        ...('summary' in w ? { summary: w.summary } : {}),
                        ...('description' in w ? { description: w.description } : {}),
                        operations: w.operations.map(o => ({
                            method: o.method,
                            ...('summary' in o ? { summary: o.summary } : {}),
                            operationId: o.operationId,
                            deprecated: ('deprecated' in o ? o.deprecated : false),
                            ...('tags' in o ? { tags: o.tags } : {}),
                        }))
                    })) } : {}),
                    paths: service.paths.map(p => {
                        return {
                            path: p.path,
                            ...('summary' in p ? { summary: p.summary } : {}),
                            ...('description' in p ? { description: p.description } : {}),
                            status: p.status,
                            ...('errors' in p ? { errors: p.errors } : {}),
                            operations: p.operations.map(o => {
                                return {
                                    method: o.method,
                                    ...('summary' in o ? { summary: o.summary } : {}),
                                    ...('description' in o ? { description: o.description } : {}),
                                    ...('operationId' in o ? { operationId: o.operationId } : {}),
                                    deprecated: ('deprecated' in o ? o.deprecated : false),
                                    ...('tags' in o ? { tags: o.tags } : {}),
                                    status: o.status,
                                    ...('errors' in o ? { errors: o.errors } : {}),
                                    ...(hasStreamingResponse(o) ? { streaming: true } : {}),
                                    ...('override' in o ? { override: o.override } : {}),
                                    metrics: {
                                        requests_total: sum('http_requests_total', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path }, { name: 'method', value: o.method.toUpperCase() }),
                                        requests_errors_total: sum('http_requests_errors_total', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path }, { name: 'method', value: o.method.toUpperCase() }),
                                        request_timestamp: max('http_request_timestamp', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path }, { name: 'method', value: o.method.toUpperCase() })
                                    }
                                }
                            })
                        }
                    }),
                }
            }
        })
        .operation('httpOperations', (req, res) => {
            const name = req.path['name']
                const service = apps.find(x => x.name === name)
                if (!service) {
                    res.rebuild(404)
                    return
                }
                const method = req.query['method']
                const path = req.query['path']
                const operations = []
                for (const p of service.paths) {
                    if (!path || p.path === path) {
                        for (const o of p.operations) {
                            if (!method || o.method.toLowerCase() === method.toLowerCase()) {
                                operations.push({
                                    ...o,
                                    // like the real API: the operation names its path
                                    path: p.path,
                                    metrics: {
                                        requests_total: sum('http_requests_total', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path}, { name: 'method', value: o.method.toUpperCase() }),
                                        requests_errors_total: sum('http_requests_errors_total', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path}, { name: 'method', value: o.method.toUpperCase() }),
                                        request_timestamp: max('http_request_timestamp', { name: 'service', value: service.name }, { name: 'endpoint', value: p.path}, { name: 'method', value: o.method.toUpperCase() })
                                    }
                                })
                            }
                        }
                    }
                }
                res.data = operations
        })
        .operation('httpWebhooks', (req, res) => {
            const name = req.path['name']
            const service = apps.find(x => x.name === name)
            if (!service) {
                res.rebuild(404)
                return
            }
            const webhook = req.query['name']
            const method = req.query['method']
            const operations = []
            for (const w of service.webhooks ?? []) {
                if (!webhook || w.name === webhook) {
                    for (const o of w.operations) {
                        if (!method || o.method.toLowerCase() === method.toLowerCase()) {
                            operations.push({ deprecated: false, ...o, status: 'valid' })
                        }
                    }
                }
            }
            res.data = operations
        })
        // The override endpoints answer like the real API but keep no state: PUT validates and echoes
        // the body, DELETE answers 204. Only POST /Zorem/... of the Petstore has an override (fixed data).
        .operation('getHttpOverride', (req, res) => {
            const found = findOverrideTarget(req, res)
            if (!found) {
                return
            }
            const { operation, method, path } = found
            if (!('override' in operation) || !operation.override) {
                overrideError(res, 404, `no override for ${method} ${path}`)
                return
            }
            res.data = { method: method.toLowerCase(), path, ...operation.override }
        })
        .operation('setHttpOverride', (req, res) => {
            const found = findOverrideTarget(req, res)
            if (!found) {
                return
            }
            const { operation, method, path } = found
            const message = validateOverride(operation, method, path, req.body)
            if (message) {
                overrideError(res, 400, message)
                return
            }
            res.data = { method: method.toLowerCase(), path, ...req.body, since: overrideSince }
        })
        .operation('removeHttpOverride', (req, res) => {
            if (!findOverrideTarget(req, res)) {
                return
            }
            res.rebuild(204)
        })
        .operation('httpOpenApi', (req, res) => {
            const serviceName = req.path['name']
            const format = req.path['format']
            const service = apps.find(x => x.name === serviceName)
            if (!service) {
                res.rebuild(404)
                return
            }
            switch (format) {
                case 'yaml':
                    res.headers['Content-Type'] = 'application/yaml'
                    res.data = service
                    return
                case 'json':
                    res.headers['Content-Type'] = 'application/json'
                    res.data = service
                    return
                default:
                    throw new Error(`Unsupported format: ${format}`)
            }
        })
}

// The time a stateless override of the mock is "set"
const overrideSince = '2023-02-15T12:00:00+01:00'

function overrideError(res: HttpResponse, statusCode: number, message: string) {
    res.rebuild(statusCode)
    res.data = { message }
}

// The operation of `?method=&path=` or the error answer (and undefined) when it can't be found
function findOverrideTarget(req: HttpRequest, res: HttpResponse) {
    const service = apps.find(x => x.name === req.path['name'])
    if (!service) {
        res.rebuild(404)
        return undefined
    }
    const method = req.query['method']
    const path = req.query['path']
    if (!method || !path) {
        overrideError(res, 400, `query parameter ${!method ? 'method' : 'path'} is required`)
        return undefined
    }
    const operation = service.paths.find(p => p.path === path)?.operations.find(o => o.method.toLowerCase() === String(method).toLowerCase())
    if (!operation) {
        overrideError(res, 404, `operation ${String(method).toUpperCase()} ${path} not found`)
        return undefined
    }
    return { operation, method: String(method).toUpperCase(), path: String(path) }
}

// The status of an override has to be defined by the operation: exact, as range (2XX) or default.
function validateOverride(operation: { method: string, responses?:{ statusCode: number | string }[] }, method: string, path: string, body: { statusCode?: number, delay?: number } | undefined): string | undefined {
    const statusCode = body?.statusCode
    const delay = body?.delay
    if (statusCode === undefined && delay === undefined) {
        return 'override needs a status code or a delay'
    }
    if (statusCode !== undefined) {
        if (statusCode < 100 || statusCode > 599) {
            return `status code ${statusCode} must be between 100 and 599`
        }
        const keys = (operation.responses ?? []).map(r => String(r.statusCode).toUpperCase())
        const defined = [String(statusCode), `${Math.floor(statusCode / 100)}XX`, 'DEFAULT'].some(k => keys.includes(k))
        if (!defined) {
            return `status code ${statusCode} is not defined for ${method} ${path}`
        }
    }
    if (delay !== undefined && delay < 0) {
        return 'delay must not be negative'
    }
    return undefined
}

// Like `Operation.HasStreamingResponse()` of the backend: a response has a streaming media type.
function hasStreamingResponse(operation: { method: string, responses?: { statusCode: number | string, contents?: { type: string }[] }[] }): boolean {
    return (operation.responses ?? []).some(r => (r.contents ?? []).some(c => streamFormat(c.type) !== undefined))
}

const category = {
    type: "object",
    properties: {
        id: {
            type: "integer",
            format: "int64",
        },
        name: {
            type: "string"
        }
    },
    xml: { name: "Category" }
}

const tag = {
    type: "object",
    properties: {
        id: {
            type: "integer",
            format: "int64"
        },
        name: {
            type: "string"
        }
    },
    xml: { name: "Tag" }
}

const pet = {
    type: ["object"],
    properties: {
        id: {
            type: "integer",
            format: "int64",
        },
        category: {
            ref: "#/components/schemas/Category",
            ...category
        },
        name: {
            type: "string",
            example: "doggie"
        },
        photoUrls: {
            type: "array",
            xml: {
                name: "photoUrl",
                wrapped: true
            },
            items: {
                type: "string"
            }
        },
        tags: {
            type: "array",
            xml: {
                name: "tag",
                wrapped: true
            },
            items: {
                ref: "#/components/schemas/Tag",
                ...tag
            }
        },
        status: {
            type: "string",
            description: "pet status in the store",
            enum: ["available", "pending", "sold"]
        }
    },
    xml: { name: "Pet" }
}

const book = {
    type: "object",
    properties: {
        id: {
            type: "string",
            example: 1
        },
        title: {
            type: "string",
            example: "The Hobbit"
        },
        author: {
            type: "string",
            example: "J.R.R. Tolkien"
        },
        year: {
            type: "integer",
            example: 1937
        }
    },
    required: ["id", "title", "author"]
}

// Mock service of the stream events below. The operations stream SSE and NDJSON, the Books API is
// the service without streaming operations.
const chatChunk = {
    type: "object",
    properties: {
        content: {
            type: "string",
            example: "Hello"
        }
    }
}

const chatLogEntry = {
    type: "object",
    properties: {
        level: {
            type: "string",
            example: "info"
        },
        message: {
            type: "string",
            example: "started"
        }
    }
}

function streamOperation(summary: string, operationId: string, type: string, schema: object) {
    return {
        method: "get",
        summary,
        operationId,
        status: 'valid',
        responses: [
            {
                statusCode: 200,
                description: "A stream of events",
                contents: [
                    {
                        type,
                        schema
                    }
                ]
            }
        ]
    }
}

export const configs = {
    'b6fea8ac-56c7-4e73-a9c0-6887640bdca8': {
        id: 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8',
        url: 'file://foo.json',
        provider: 'file',
        time: '2023-02-15T08:49:25.482366+01:00',
        data: 'http://localhost:8090/api/services/http/Swagger%20Petstore',
        refs: [
            {
                id: 'b6fea8ac-56c7-4e73-a9c0-6887640bdba8',
                url: 'file://foo2.json',
                provider: 'file',
                time: '2023-02-28T08:49:25.482366+01:00',
                data: 'http://localhost:8090/api/services/http/Swagger%20Petstore',
            }
        ],
        filename: 'petstore.json',
        tags: ['Tag1', 'Tag2'],
    },
    'b6fea8ac-56c7-4e73-a9c0-4487640bdca8': {
        id: 'b6fea8ac-56c7-4e73-a9c0-4487640bdca8',
        url: 'https://github.com/marle3003/mokapi.git?file=foo.json&ref=main',
        provider: 'git',
        time: '2023-02-15T08:49:25.482366+01:00',
        data: 'http://localhost:8090/api/services/http/Swagger%20Petstore',
        refs: [],
        filename: 'petstore.json'
    }
}

export const apps = [
    {
        name: "Swagger Petstore",
        description: "This is a sample server Petstore server. You can find out more about at [http://swagger.io](http://swagger.io)",
        version: "1.0.6",
        contact: {
            name: "Swagger Petstore Team",
            email: "petstore@petstore.com"
        },
        metrics: metrics.filter(x => x.name.startsWith("http") && x.name.includes('service="Swagger Petstore"')),
        servers: [
            {
                url: "http://localhost:8080",
                description: "Server is mocked by *mokapi*"
            }
        ],
        status: 'valid',
        // unsorted on purpose: the dashboard sorts webhooks by name and methods in a fixed order
        webhooks: [
            {
                name: "petUpdated",
                summary: "A pet changed in the store",
                operations: [
                    {
                        method: "put",
                        summary: "Pet was replaced",
                        operationId: "petUpdatedPut",
                        tags: ["pet"],
                        requestBody: {
                            description: "The updated pet",
                            required: true,
                            contents: [
                                {
                                    type: "application/json",
                                    schema: pet
                                }
                            ]
                        },
                        responses: [
                            {
                                statusCode: 200,
                                description: "The receiver accepted the update"
                            }
                        ],
                    },
                    {
                        method: "post",
                        summary: "Pet was changed partially",
                        operationId: "petUpdatedPost",
                        deprecated: true,
                        tags: ["pet"],
                        responses: [
                            {
                                statusCode: 200,
                                description: "The receiver accepted the update"
                            }
                        ],
                    }
                ]
            },
            {
                name: "newPet",
                summary: "A new pet is in the store",
                description: "Sent to the subscriber when a pet was added to the store.",
                operations: [
                    {
                        method: "post",
                        summary: "Notify about the new pet",
                        operationId: "newPet",
                        tags: ["pet"],
                        parameters: [
                            {
                                type: "header",
                                name: "X-Signature",
                                schema: { type: "string" },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            }
                        ],
                        requestBody: {
                            description: "Information about the new pet",
                            required: true,
                            contents: [
                                {
                                    type: "application/json",
                                    schema: pet
                                }
                            ]
                        },
                        responses: [
                            {
                                statusCode: 200,
                                description: "The receiver accepted the notification"
                            }
                        ],
                    }
                ]
            },
            {
                name: "inventoryLow",
                operations: [
                    {
                        method: "post",
                        operationId: "inventoryLow",
                        responses: [
                            {
                                statusCode: 204,
                                description: "The receiver accepted the notification"
                            }
                        ],
                    }
                ]
            }
        ],
        paths: [
            {
                path: "/pet",
                summary: "Everything about your Pets",
                status: 'valid',
                operations: [
                    {
                        method: "post",
                        summary: "Add a new pet to the store",
                        operationId: "addPet",
                        deprecated: true,
                        tags: ["pet", "post"],
                        status: 'valid',
                        parameters: [
                            {
                                type: "query",
                                name: "$format",
                                schema: { type: "string" },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            }
                        ],
                        requestBody: {
                            description: "Create a new pet in the store",
                            required: true,
                            contents: [
                                {
                                    type: "application/json",
                                    schema: pet
                                },
                                {
                                    type: "application/xml",
                                    schema: pet
                                },
                                {
                                    type: "application/yaml",
                                    schema: pet
                                }
                            ]
                        },
                        responses: [
                            {
                                statusCode: 200,
                                description: "Successful operation",
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: pet
                                    }
                                ]
                            },
                            {
                                statusCode: 400,
                                description: "Invalid ID supplied",
                                headers: [
                                    {
                                        name: "petId",
                                        description: "Status values that need to be considered for filter",
                                        schema: {
                                            type: "number"
                                        }
                                    }
                                ]
                            }
                        ],
                        security: [
                            {
                                foo: {
                                    scopes: [],
                                    configs: {
                                        type: "apiKey",
                                        in: "header",
                                        name: "X-API-Key"
                                    }
                                },
                            },
                            {
                                foo: {
                                    scopes: [],
                                    configs: {
                                        type: "apiKey",
                                        in: "header",
                                        name: "X-API-Key"
                                    }
                                },
                                bar: {
                                    scopes: ["read_pets"],
                                    configs: {
                                        type: "oauth2",
                                        flows: {
                                            implicit: {
                                                authorizationUrl: "https://api.example.com/oauth2/authorize",
                                                scopes: {
                                                    read_pets: "read your pets",
                                                    write_pets: "modify pets in your account",
                                                }
                                            }
                                        }
                                    }
                                }
                            },
                            {
                                basicAuth: {
                                    scopes: [],
                                    configs: {
                                        type: "http",
                                        scheme: "basic"
                                    }
                                }
                            },
                            {
                                bearerAuth: {
                                    scopes: [],
                                    configs: {
                                        type: "http",
                                        scheme: "bearer",
                                        bearerFormat: "JWT"
                                    }
                                }
                            }
                        ]
                    }
                ]
            },
            {
                path: "/pet/findByStatus",
                status: 'valid',
                operations: [
                    {
                        method: "get",
                        summary: "Finds Pets by status",
                        description: "Multiple status values **can** be provided with comma separated strings",
                        operationId: "findPetsByStatus",
                        tags: ["pet"],
                        status: 'valid',
                        parameters: [
                            {
                                name: "status",
                                type: "query",
                                description: "Status values that need to be considered for filter",
                                required: true,
                                style: "form",
                                explode: true,
                                schema: {
                                    type: "array",
                                    items: {
                                        type: "string",
                                        enum: ["available", "pending", "sold"]
                                    }
                                },
                                deprecated: false,
                                allowReserved: false
                            }
                        ],
                        responses: [
                            {
                                statusCode: 200,
                                description: "successful operation",
                                headers: [
                                    {
                                        name: "Expires-After",
                                        schema: { type: "string", format: "date-time" },
                                        description: "date in UTC when token expires",
                                    }
                                ],
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: {
                                            type: "array",
                                            items: {
                                                ref: "#/components/schemas/Pet",
                                                ...pet
                                            }
                                        }
                                    },
                                    {
                                        type: "application/xml",
                                        schema: {
                                            type: "array",
                                            items: {
                                                ref: "#/components/schemas/Pet",
                                                ...pet
                                            },
                                            xml: {
                                                wrapped: true
                                            }
                                        }
                                    }
                                ]
                            },
                            {
                                statusCode: 500,
                                description: "server error",
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: {
                                            type: "object",
                                            properties: {
                                                error: {
                                                    type: "number"
                                                },
                                                message: {
                                                    type: "string"
                                                }
                                            }
                                        }
                                    }
                                ]
                            }
                        ]
                    }
                ]
            },
            {
                path: "/pet/{petId}",
                status: 'valid',
                operations: [
                    {
                        method: "post",
                        summary: "Updates a pet in the store with form data",
                        tags: ["pet", "post"],
                        status: 'valid',
                        parameters: [
                            {
                                name: "name",
                                type: "formData",
                                description: "Updated name of the pet",
                                schema: {
                                    type: "string"
                                },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            },
                            {
                                name: "status",
                                type: "formData",
                                description: "Updated status of the pet",
                                schema: {
                                    type: "string"
                                },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            },
                            {
                                name: "petId",
                                type: "path",
                                description: "ID of pet that needs to be updated",
                                schema: {
                                    type: "integer",
                                    format: "int64"
                                },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            }
                        ],
                        responses: [
                            {
                                statusCode: 200,
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: {
                                            type: "object",
                                            properties: {
                                                id: {
                                                    type: "integer",
                                                    format: "int64"
                                                },
                                                name: {
                                                    type: "string"
                                                },
                                                status: {
                                                    type: "string"
                                                }
                                            }
                                        }
                                    }
                                ]
                            }
                        ]
                    },
                    {
                        method: "get",
                        summary: "Returns a single pet",
                        tags: ["pet"],
                        status: 'valid',
                        parameters: [
                            {
                                name: "petId",
                                type: "path",
                                description: "ID of pet to return",
                                schema: {
                                    type: "integer",
                                    format: "int64"
                                },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            }
                        ],
                        responses: [
                            {
                                statusCode: 200,
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: pet
                                    }
                                ]
                            }
                        ]
                    },
                    {
                        method: "delete",
                        summary: "Deletes a pet",
                        tags: ["pet"],
                        status: 'valid',
                        parameters: [
                            {
                                name: "petId",
                                type: "path",
                                description: "Pet id to delete",
                                schema: {
                                    type: "integer",
                                    format: "int64"
                                },
                                required: false,
                                deprecated: false,
                                explode: false,
                                allowReserved: false
                            }
                        ],
                        responses: [
                            {
                                statusCode: 400,
                                description: "Invalid pet value"
                            }
                        ]
                    }
                ]
            },
            {
                path: "/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod",
                summary: "A long path example",
                status: 'valid',
                operations: [
                    {
                        method: "post",
                        summary: "A long path example",
                        tags: ["custom", "post"],
                        status: 'valid',
                        // the only override of the mock: 503 is not defined, so it comes from `default`
                        override: { statusCode: 503, delay: 2000, since: '2023-02-14T10:30:00+01:00' },
                        requestBody: {
                            description: "Create a new pet in the store",
                            contents: [
                                {
                                    type: "application/json",
                                    schema: pet
                                }
                            ]
                        },
                        responses: [
                            {
                                statusCode: 'default',
                                description: 'Unexpected error'
                            },
                            {
                                statusCode: 400,
                                description: "Invalid ID supplied",
                                headers: [
                                    {
                                        name: "petId",
                                        description: "Status values that need to be considered for filter",
                                        schema: {
                                            type: "number"
                                        }
                                    }
                                ]
                            },
                            {
                                statusCode: 200,
                                description: "Successful operation",
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: pet
                                    }
                                ]
                            }
                        ]
                    }
                ]
            }
        ],
        tags: [
            {
                name: "pet",
                summary: "Everything about your Pets"
            },
            {
                name: "custom",
                summary: "Access to Petstore orders"
            }
        ],
        configs: [
            configs['b6fea8ac-56c7-4e73-a9c0-6887640bdca8']
        ]
    },
    {
        name: "Books API",
        description: "A simple API to manage books in a library",
        version: "1.0.0",
        metrics: metrics.filter(x => x.name.startsWith("http") && x.name.includes('service="Books API"')),
        servers: [
            {
                url: "https://api.example.com/v1",
            }
        ],
        status: 'invalid',
        configs: [
            ...Object.values(configs),
            ...Object.values(kafkaConfigs),
            ...Object.values(jobConfigs)
        ],
        paths: [
            {
                path: "/books",
                status: 'valid',
                operations: [
                    {
                        method: "get",
                        summary: "Get books from the store",
                        operationId: "listBooks",
                        tags: ["books"],
                        status: 'valid',
                        responses: [
                            {
                                statusCode: 200,
                                description: "A list of books",
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: {
                                            type: "array",
                                            items: book
                                        }
                                    }
                                ]
                            },
                        ],
                    },
                    {
                        method: "post",
                        summary: "Add a new book",
                        operationId: "addBook",
                        tags: ["books"],
                        status: 'valid',
                        requestBody: {
                            required: true,
                            contents: [
                                {
                                    type: "application/json",
                                    schema: book
                                }
                            ]
                        },
                        responses: [
                            {
                                statusCode: 201,
                                description: "The created book",
                                contents: [
                                    {
                                        type: "application/json",
                                        schema: book
                                    }
                                ]
                            },
                        ],
                    }
                ]
            },
            {
                // six methods: their badges must wrap inside the narrow Operations column
                path: "/books/{id}",
                status: 'valid',
                operations: [
                    {
                        method: "get",
                        operationId: "getBook",
                        status: 'valid',
                    },
                    {
                        method: "put",
                        operationId: "putBook",
                        status: 'valid',
                    },
                    {
                        method: "patch",
                        operationId: "patchBook",
                        status: 'valid',
                    },
                    {
                        method: "delete",
                        operationId: "deleteBook",
                        status: 'valid',
                    },
                    {
                        method: "head",
                        operationId: "headBook",
                        status: 'valid',
                    },
                    {
                        method: "options",
                        operationId: "optionsBook",
                        status: 'valid',
                    },
                ]
            },
            {
                path: "/users",
                status: 'valid',
                operations: [
                    {
                        method: "get",
                        summary: "Get users from the store",
                        operationId: "listUsers",
                        status: 'invalid',
                        errors: [{ message: "An example error message for this operation" }],
                    }
                ]
            }
        ],
        tags: [
            {
                name: "books",
                description: "Manage the books of the library"
            }
        ]
    },
    {
        name: "Chat API",
        description: "Streams chat completions, logs and notifications",
        version: "1.0.0",
        servers: [
            {
                url: "http://127.0.0.1:18083",
            }
        ],
        status: 'valid',
        configs: [serviceFiles.chat],
        paths: [
            {
                path: "/chat",
                status: 'valid',
                operations: [streamOperation("Stream a chat completion", "streamChat", "text/event-stream", chatChunk)]
            },
            {
                path: "/chat/cut",
                status: 'valid',
                operations: [streamOperation("Stream a long chat completion", "streamChatCut", "text/event-stream", chatChunk)]
            },
            {
                path: "/logs",
                status: 'valid',
                operations: [streamOperation("Stream log entries", "streamLogs", "application/x-ndjson", chatLogEntry)]
            },
            {
                path: "/notifications",
                status: 'valid',
                operations: [streamOperation("Stream notifications", "streamNotifications", "text/event-stream", chatChunk)]
            }
        ]
    }
]

// Requests of the operation that has the override of the mock (POST of the long path, see `apps`),
// older than all other events so the order of the other logs stays. 2 got the override (503 after
// 2000 ms), 1 didn't: a handler had started a stream.
const overriddenPath = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'

// The trace of both requests. The handler of 2 answers 404, the override then replaces it with 503
// (the data of the new response is generated again). In 1 the handler started a stream.
const overrideSnapshot = (statusCode: number, data: object) => JSON.stringify({ statusCode, headers: {}, body: '', data, schema: { type: 'object' }, context: {} })
const overrideHandlerTags = { name: 'findPet', file: 'examples/mokapi/pets.js', fileKey: 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8' }
const overrideTraceStart: HttpTraceStep[] = [
    { kind: 'operation', method: 'POST', path: overriddenPath },
    { kind: 'request' },
    { kind: 'status', statusCode: 200, reason: 'firstSuccess' },
    { kind: 'contentType', contentType: 'application/json', reason: 'noAccept' },
    { kind: 'data', source: 'schema' }
]

const overrideActions = [{
    duration: 2,
    tags: { ...overrideHandlerTags, event: 'http' },
    logs: [],
    parameters: [
        JSON.stringify({ method: 'POST', url: `http://127.0.0.1:18080${overriddenPath}`, body: { name: 'Rex' } }),
        overrideSnapshot(404, { message: 'pet not found' })
    ]
}]

const overrideTrace: HttpTraceStep[] = [
    ...overrideTraceStart,
    {
        kind: 'handler', tags: overrideHandlerTags, duration: 2, action: 0,
        before: overrideSnapshot(200, { name: 'Rex' }),
        changes: [
            { path: 'statusCode', kind: 'changed', old: '200', new: '404' },
            { path: 'data.name', kind: 'removed', old: '"Rex"' },
            { path: 'data.message', kind: 'added', new: '"pet not found"' }
        ]
    },
    {
        kind: 'override', statusCode: 503, delay: 2000,
        before: overrideSnapshot(404, { message: 'pet not found' }),
        after: overrideSnapshot(503, { message: 'unavailable' }),
        changes: [
            { path: 'statusCode', kind: 'changed', old: '404', new: '503' },
            { path: 'data.message', kind: 'changed', old: '"pet not found"', new: '"unavailable"' }
        ]
    },
    { kind: 'response', response: 'default', contentTypeSource: 'negotiated', bodySource: 'data' }
]

const overrideSkippedTrace: HttpTraceStep[] = [
    ...overrideTraceStart,
    { kind: 'handler', tags: overrideHandlerTags, duration: 2, startedStream: true },
    { kind: 'override', statusCode: 503, delay: 2000, skipped: 'stream' },
    { kind: 'response', contentTypeSource: 'negotiated', bodySource: 'stream' }
]

function overrideEvent(n: number, response: object, override: { statusCode?: number, delay?: number, skipped?: 'stream' }, trace: HttpTraceStep[], actions: object[] = []) {
    return {
        id: `0e0000${n}0-0000-4000-8000-00000000000${n}`,
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: overriddenPath, method: 'POST' },
        time: `2023-02-10T10:0${n}:00.000000+01:00`,
        data: {
            request: { method: 'POST', url: `http://127.0.0.1:18080${overriddenPath}`, contentType: 'application/json', body: '{"name":"Rex"}' },
            response,
            duration: 2010,
            actions,
            trace,
            override,
            clientIP: '10.0.0.7'
        }
    }
}

const overrideEvents = [
    overrideEvent(2, { statusCode: 503, headers: { 'Content-Type': 'application/json' }, body: '{"message":"unavailable"}' }, { statusCode: 503, delay: 2000 }, overrideTrace, overrideActions),
    overrideEvent(1, { statusCode: 200, headers: { 'Content-Type': 'application/json' }, body: '{"name":"Rex"}' }, { statusCode: 503, delay: 2000, skipped: 'stream' }, overrideSkippedTrace)
]

const petstoreEvents = [
    {
        id: "9e058601-562a-4063-a3b2-066ba624893a",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/pet",
            method: 'POST'
        },
        time: '2023-02-13T08:49:25.482366+01:00',
        data: {
            deprecated: true,
            request: {
                method: "POST",
                url: "http://127.0.0.1:18080/pet",
                parameters: [
                    {
                        name: 'Accept-Encoding',
                        type: 'header',
                        raw: 'gzip, deflate'
                    },
                    {
                        name: 'LongHeader',
                        type: 'header',
                        raw: 'Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet. Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet.'
                    }
                ],
                contentType: "application/xml",
                body: "<foo bar=test><child><key>foo</key><value>bar</value></child>"
            },
            response: {
                statusCode: 200,
                headers: {
                    "Content-Type": "application/json"
                },
                body: "{\"foo\":\"bar\"}"
            },
            duration: 30016,
            actions: [
                {
                    duration: 20,
                    tags: {
                        name: "dashboard",
                        file: "examples/mokapi/http_handler.js",
                        fileKey: "b6fea8ac-56c7-4e73-a9c0-6887640bdca8",
                        event: "http"
                    },
                    logs: [
                        { level: 'info', message: 'a custom log message, see https://mokapi.io' },
                        { level: 'warn', message: 'a warn log message' },
                        { level: 'error', message: 'a error log message' },
                        { level: 'debug', message: 'a debug log message' }
                    ],
                    parameters: [
                        JSON.stringify({
                            method: "POST",
                            url: "http://127.0.0.1:18080/pet",
                            parameters: [
                                {
                                    name: 'Accept-Encoding',
                                    type: 'header',
                                    raw: 'gzip, deflate'
                                }
                            ],
                            contentType: "application/xml",
                            body: "<foo bar=test><child><key>foo</key><value>bar</value></child>"
                        }),
                        JSON.stringify({
                            statusCode: 200,
                            headers: {
                                "Content-Type": "application/json"
                            },
                            data: { "foo": "bar" }
                        })
                    ]
                }
            ],
            clientIP: '127.0.0.1'
        },
    },
    {
        id: "a5348a42-b69d-409f-8698-044d2ba845a3",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/pet/findByStatus",
            method: 'GET'
        },
        time: '2023-02-13T09:49:25.482366+01:00',
        failure: { status: 'Script error', reason: 'An example script error message' },
        data: {
            request: {
                method: "GET",
                url: "http://127.0.0.1:18080/pet/findByStatus",
                contentType: "application/json",
                body: "{\"foo\":\"bar\",\"child\":{\"key\":\"val\"}}",
                parameters: [
                    {
                        name: "foo",
                        type: "query",
                        value: "bar",
                        raw: "bar"
                    }
                ]
            },
            response: {
                statusCode: 201,
                headers: {
                    "Content-Type": "application/json",
                    "Set-Cookie": "sessionId=38afes6v3"
                },
                size: 512
            },
            duration: 133,
            actions: [
                {
                    duration: 20,
                    tags: {
                        name: "dashboard",
                        file: "examples/mokapi/http_handler.js",
                        fileKey: "b6fea8ac-56c7-4e73-a9c0-4487640bdca8",
                        event: "http"
                    },
                    error: {
                        message: 'An example script error message'
                    }
                }
            ],
            clientIP: '127.0.0.1'
        }
    },
    {
        id: "a5348a42-b69d-409f-8600-044d2ba845a3",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/pet/findByStatus",
            method: 'GET'
        },
        time: '2023-02-13T09:49:25.482366+01:00',
        data: {
            request: {
                method: "GET",
                url: "http://127.0.0.1:18080/pet/findByStatus",
                parameters: [
                    {
                        name: "foo",
                        type: "query",
                        value: "bar",
                        raw: "bar"
                    }
                ]
            },
            response: {
                statusCode: 201,
                headers: {
                    "Content-Type": "application/json",
                    "Set-Cookie": "sessionId=38afes7a8"
                },
                size: 512
            },
            duration: 133,
            actions: [
                {
                    duration: 20,
                    tags: {
                        name: "dashboard",
                        file: "examples/mokapi/http_handler.js",
                        fileKey: "b6fea8ac-56c7-4e73-a9c0-4487640bdca8",
                        event: "http"
                    }
                }
            ],
            clientIP: '127.0.0.1'
        }
    },
    {
        id: "ac509b4f-9254-4bb7-abbb-90c100310ad7",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/pet",
            method: 'POST'
        },
        time: '2023-02-13T10:05:25.583366+01:00',
        data: {
            request: {
                method: "POST",
                url: "http://127.0.0.1:18080/pet",
                contentType: "application/json",
                body: `{"id": 0,"category": {"id": 0,"name": "string"},"name": "doggie","photoUrls": ["string"],"tags":[{"id": 0,"name": "string"}],"status": "available"}`,
            },
            response: {
                statusCode: 500,
                headers: {
                    "Content-Type": "application/json",
                },
                body: `{"id": 0,"category": {"id": 0,"name": "string"},"name": "doggie","photoUrls": ["string"],"tags":[{"id": 0,"name": "string"}],"status": "available"}`,
                size: 512
            },
            duration: 133,
            actions: [
                {
                    duration: 20,
                    tags: {
                        name: "pet store",
                        file: "examples/mokapi/http_handler.js",
                        fileKey: "b6fea8ac-56c7-4e73-a9c0-6887640bdca8",
                        event: "http"
                    }
                }
            ],
            clientIP: '127.0.0.1'
        }
    },
    {
        id: "a5409fc1-6a5a-4c0b-be39-a6b80885e41b",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/requestWithParams",
            method: 'GET'
        },
        time: '2023-02-13T10:05:25.583366+01:00',
        data: {
            request: {
                method: "GET",
                url: "http://127.0.0.1:18080/requestWithParams",
                contentType: "application/json",
                parameters: [
                    {
                        name: "foo",
                        type: "query",
                        value: `"bar"`,
                        raw: "bar"
                    },
                    {
                        name: "debug",
                        type: "header",
                        value: `{"foo":"bar"}`,
                        raw: "bar"
                    },
                    {
                        name: "noSpec",
                        type: "header",
                        raw: "bar"
                    }
                ]
            },
            response: {
                statusCode: 500,
                headers: {
                    "Content-Type": "application/json",
                },
                body: `{"id": 0,"category": {"id": 0,"name": "string"},"name": "doggie","photoUrls": ["string"],"tags":[{"id": 0,"name": "string"}],"status": "available"}`,
                size: 512
            },
            duration: 133,
            clientIP: '192.0.1.127'
        }
    },
    {
        id: "6f954c79-c8ff-45bb-bddf-c88da57d53d9",
        traits: {
            namespace: "http",
            type: 'request',
            name: "Swagger Petstore",
            path: "/requestWithParams",
            method: 'GET'
        },
        time: '2023-02-13T10:05:25.583366+01:00',
        data: {
            request: {
                method: "GET",
                url: "http://127.0.0.1:18080/requestWithParams",
                contentType: "application/json",
                parameters: [],
                body: '"Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor"'
            },
            response: {
                statusCode: 200,
                headers: {
                    "Content-Type": "application/json",
                },
                body: `"Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor"`,
                size: 512
            },
            duration: 133,
            actions: [
                {
                    duration: 20,
                    tags: {
                        name: "dashboard",
                        file: "examples/mokapi/http_handler.js",
                        fileKey: "b6fea8ac-56c7-4e73-a9c0-6887640bdca8",
                        event: "http"
                    },
                    logs: [],
                    parameters: [
                        JSON.stringify({
                            method: "POST",
                            url: "http://127.0.0.1:18080/pet",
                            parameters: [
                                {
                                    name: 'Accept-Encoding',
                                    type: 'header',
                                    raw: 'gzip, deflate'
                                }
                            ],
                            contentType: "application/xml",
                            body: {
                                truncated: true,
                                size: 1000,
                                hash: 'abc',
                                preview: 'Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor'
                            }
                        }),
                        JSON.stringify({
                            statusCode: 200,
                            headers: {
                                "Content-Type": "application/json"
                            },
                            data: {
                                truncated: true,
                                size: 1000,
                                hash: 'abc',
                                preview: 'Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor'
                            }
                        })
                    ]
                }
            ],
            clientIP: '192.0.1.127'
        }
    }
]

// Twelve requests of the Books API, newest first like the real API. More than one page at page
// size 10, with GET and POST, status 200, 201, 400, 404 and 500 and two client IPs. The request
// dd000011-0000-4000-8000-000000000011 has parameters, a body, response headers and a full trace with
// two recorded handlers; dd000007-0000-4000-8000-000000000007 (400) has a trace that ends with a
// failed Request step; dd000004-0000-4000-8000-000000000004 has a trace with handlers without
// changes: groups at steps 6-8 and 10-11, a single one at step 13.
function booksEvent(n: number, method: 'GET' | 'POST', path: string, statusCode: number, duration: number, clientIP = '10.0.0.5', details: { request?: object, response?: object, data?: object, failure?: EventFailure } = {}) {
    const nn = String(n).padStart(2, '0')
    return {
        id: `dd0000${nn}-0000-4000-8000-0000000000${nn}`,
        traits: { namespace: 'http', name: 'Books API', path, method, type: 'request' },
        time: `2023-02-14T10:${nn}:00.000000+01:00`,
        ...(details.failure ? { failure: details.failure } : {}),
        data: {
            request: { method, url: `http://127.0.0.1:18080${path}`, ...details.request },
            response: { statusCode, headers: { 'Content-Type': 'application/json' }, size: 64, ...details.response },
            duration,
            clientIP,
            ...details.data
        }
    }
}

const booksHandlerFile = 'examples/mokapi/books.js'
const booksHandlerKey = 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8'

function booksAction(name: string, duration: number, request: object, response: object, logs: { level: string, message: string }[] = []) {
    return {
        duration,
        tags: { name, file: booksHandlerFile, fileKey: booksHandlerKey, event: 'http' },
        logs,
        parameters: [JSON.stringify(request), JSON.stringify(response)]
    }
}

// The response Mokapi built before the first handler ran: the generated book is a draft
const bookBefore = { id: 42, title: 'Untitled', author: 'Unknown', isbn: '978-0135957059', year: 2019, pages: 352, publisher: 'Addison-Wesley', language: 'en', edition: 2, format: 'paperback', series: 'Classics', price: 39.99, rating: 4.8, draft: true }
// The handler `cors` adds 64 tags, more changes than a step lists (50 and 14 more)
const corsChanges = Array.from({ length: 50 }, (_, i): HttpTraceChange => ({ path: `data.tags[${i}]`, kind: 'added', new: `"tag-${i}"` }))

// no longer a draft: JSON leaves out the undefined field
const bookCreated = { ...bookBefore, title: 'The Pragmatic Programmer', author: 'Andrew Hunt', draft: undefined }
const bookWithTags = { ...bookCreated, tags: Array.from({ length: 64 }, (_, i) => `tag-${i}`) }

const addBookActions = [
    booksAction('addBook', 3,
        { method: 'POST', url: 'http://127.0.0.1:18080/books', body: { title: 'The Pragmatic Programmer' } },
        { statusCode: 201, headers: { Location: '/books/42' }, body: '', data: bookCreated },
        [{ level: 'info', message: 'book 42 created' }]),
    booksAction('cors', 1,
        { method: 'POST', url: 'http://127.0.0.1:18080/books' },
        { statusCode: 201, headers: { Location: '/books/42' }, body: '', data: bookWithTags })
]

const addBookTrace: HttpTraceStep[] = [
    { kind: 'operation', method: 'POST', path: '/books', operationId: 'addBook' },
    { kind: 'request' },
    { kind: 'status', statusCode: 201, reason: 'firstSuccess' },
    { kind: 'contentType', contentType: 'application/json', reason: 'accept', accept: 'application/json', matched: 'application/json' },
    { kind: 'data', source: 'examples', example: 'classic', examples: 3 },
    {
        kind: 'handler', tags: { name: 'addBook', file: booksHandlerFile, fileKey: booksHandlerKey }, duration: 3, action: 0,
        before: JSON.stringify({ statusCode: 200, headers: {}, body: '', data: bookBefore, schema: { type: 'object' }, context: {} }),
        changes: [
            { path: 'statusCode', kind: 'changed', old: '200', new: '201' },
            { path: 'headers.Location', kind: 'added', new: '"/books/42"' },
            { path: 'data.author', kind: 'changed', old: '"Unknown"', new: '"Andrew Hunt"' },
            { path: 'data.title', kind: 'changed', old: '"Untitled"', new: '"The Pragmatic Programmer"' },
            { path: 'data.draft', kind: 'removed', old: 'true' }
        ]
    },
    { kind: 'handler', tags: { name: 'audit', file: 'playground:///audit.ts' }, duration: 0 },
    {
        kind: 'handler', tags: { name: 'cors', file: booksHandlerFile, fileKey: booksHandlerKey }, duration: 1, action: 1,
        changes: corsChanges, moreChanges: 14, stoppedPropagation: true
    },
    { kind: 'response', response: '201', contentTypeSource: 'negotiated', bodySource: 'data' }
]

// Handlers that run for every request, most of them do nothing
const idleHandler = (file: string, name: string, before?: string): HttpTraceStep => ({ kind: 'handler', tags: { name, file }, duration: 0, before })
const idleBookResponse = { statusCode: 200, headers: {}, body: '', data: bookBefore, schema: { type: 'object' }, context: {} }

const idleHandlersActions = [
    booksAction('metrics', 0,
        { method: 'POST', url: 'http://127.0.0.1:18080/books' },
        idleBookResponse,
        [{ level: 'info', message: 'request counted' }]),
    booksAction('status', 1,
        { method: 'POST', url: 'http://127.0.0.1:18080/books' },
        { ...idleBookResponse, statusCode: 201 })
]

const idleHandlersTrace: HttpTraceStep[] = [
    { kind: 'operation', method: 'POST', path: '/books', operationId: 'addBook' },
    { kind: 'request' },
    { kind: 'status', statusCode: 201, reason: 'firstSuccess' },
    { kind: 'contentType', contentType: 'application/json', reason: 'accept', accept: 'application/json', matched: 'application/json' },
    { kind: 'data', source: 'examples', example: 'classic', examples: 3 },
    idleHandler('examples/mokapi/cors.js', 'cors', JSON.stringify(idleBookResponse)),
    idleHandler('examples/mokapi/auth.js', 'auth'),
    idleHandler('examples/mokapi/audit.js', 'audit'),
    { kind: 'handler', tags: { name: 'metrics', file: booksHandlerFile, fileKey: booksHandlerKey }, duration: 0, action: 0 },
    idleHandler('examples/mokapi/rate-limit.js', 'rateLimit'),
    idleHandler('examples/mokapi/tracing.js', 'tracing'),
    {
        kind: 'handler', tags: { name: 'status', file: booksHandlerFile, fileKey: booksHandlerKey }, duration: 1, action: 1,
        changes: [{ path: 'statusCode', kind: 'changed', old: '200', new: '201' }]
    },
    idleHandler('examples/mokapi/compression.js', 'compression'),
    { kind: 'response', response: '201', contentTypeSource: 'negotiated', bodySource: 'data' }
]

// Mokapi answered the request with its own error, which it also records as `error` of the event
const invalidBook = `read request body 'application/json' failed: 2 validation errors:
\t- /year: invalid type, expected integer but got string (type)
\t- /: required properties are missing: author (required)`

const invalidBookTrace: HttpTraceStep[] = [
    { kind: 'operation', method: 'POST', path: '/books', operationId: 'addBook' },
    { kind: 'request', error: invalidBook }
]

const booksEvents = [
    booksEvent(12, 'GET', '/books', 200, 25),
    booksEvent(11, 'POST', '/books', 201, 48, '10.0.0.5', {
        request: {
            contentType: 'application/json',
            parameters: [
                { name: 'dryRun', type: 'query', value: 'false', raw: 'false' },
                { name: 'Accept', type: 'header', raw: 'application/json' },
                { name: 'X-Trace', type: 'header', raw: 'trace-11' }
            ],
            body: '{"title":"The Pragmatic Programmer","author":"Andrew Hunt"}'
        },
        response: {
            headers: { 'Content-Type': 'application/json', 'Location': '/books/42', 'X-Request-Id': 'req-11' },
            body: '{"id":42,"title":"The Pragmatic Programmer"}',
            size: 44
        },
        data: { actions: addBookActions, trace: addBookTrace }
    }),
    booksEvent(10, 'GET', '/books', 200, 21),
    booksEvent(9, 'GET', '/users', 200, 12),
    booksEvent(8, 'GET', '/books', 404, 8, '10.0.0.9'),
    booksEvent(7, 'POST', '/books', 500, 15, '10.0.0.5', {
        request: { contentType: 'application/json', body: '{"title":"The Pragmatic Programmer","year":"1999"}' },
        response: { headers: { 'Content-Type': 'text/plain; charset=utf-8' }, body: invalidBook, size: invalidBook.length },
        data: {
            trace: invalidBookTrace,
            error: invalidBook,
            validationErrors: [
                { location: 'request.body', path: '/year', keyword: 'type', message: 'invalid type, expected integer but got string' },
                { location: 'request.body', path: '', keyword: 'required', message: 'required properties are missing: author' }
            ]
        },
        failure: { status: '500 Internal Server Error', reason: invalidBook }
    }),
    booksEvent(6, 'GET', '/books', 200, 19),
    booksEvent(5, 'GET', '/users', 500, 230, '10.0.0.9'),
    booksEvent(4, 'POST', '/books', 201, 52, '10.0.0.5', { data: { actions: idleHandlersActions, trace: idleHandlersTrace } }),
    booksEvent(3, 'GET', '/books', 200, 17),
    booksEvent(2, 'GET', '/books', 404, 9),
    booksEvent(1, 'GET', '/users', 200, 11)
]

// Streamed responses (SSE and NDJSON) of an LLM chat API, newest first. The request event has
// `eventCount`, the number of all messages sent. The messages are events of their own (type
// `stream-message`, `streamId` is the id of the request event) and are only listed for a query with
// a `streamId`. 3: the store kept only the newest 30 of 1200 messages, one of them is truncated.
// 4: a feed that is still open (`open: true`, no duration yet).
function streamEvent(n: number, path: string, contentType: string, response: object, data: object = {}) {
    return {
        id: `ff00000${n}-0000-4000-8000-00000000000${n}`,
        traits: { namespace: 'http', type: 'request', name: 'Chat API', path, method: 'GET' },
        time: `2023-02-14T12:0${n}:00.000000+01:00`,
        data: {
            request: { method: 'GET', url: `http://127.0.0.1:18083${path}` },
            response: { statusCode: 200, headers: { 'Content-Type': contentType }, ...response },
            duration: 305,
            clientIP: '10.0.0.5',
            ...data
        }
    }
}

const streamEvents = [
    streamEvent(4, '/notifications', 'text/event-stream', {
        body: 'data: {"message":"order created"}\n\n',
        size: 35,
        eventCount: 1
    }, { duration: 0, open: true }),
    streamEvent(3, '/chat/cut', 'text/event-stream', {
        body: 'data: {"content":"one"}\n\ndata: {"content":"two"}\n\n',
        size: 1048900,
        eventCount: 1200
    }),
    streamEvent(2, '/logs', 'application/x-ndjson', {
        body: '{"level":"info","message":"started"}\n{"level":"warn","message":"slow"}\n',
        size: 71,
        eventCount: 2
    }),
    streamEvent(1, '/chat', 'text/event-stream', {
        body: 'event: chunk\nid: 1\nretry: 3000\ndata: {"content":"Hello"}\n\ndata: {"content":" world"}\n\ndata: [DONE]\n\n',
        size: 100,
        eventCount: 3
    })
]

const streamStart = Date.parse('2023-02-14T12:00:00+01:00')

function streamMessage(n: number, path: string, data: { index: number, offset: number, data: string, event?: string, id?: string, retry?: string, truncated?: boolean }) {
    return {
        id: `fa00000${n}-0000-4000-8000-${String(data.index).padStart(12, '0')}`,
        traits: { namespace: 'http', name: 'Chat API', path, type: 'stream-message', streamId: `ff00000${n}-0000-4000-8000-00000000000${n}` },
        time: new Date(streamStart + n * 60000 + data.offset).toISOString(),
        data
    }
}

const evictedMessages = Array.from({ length: 30 }, (_, i) => {
    const index = 1200 - i
    const truncated = index === 1185
    // the newest message is long: it must stay on one line in the narrow request panel
    const long = index === 1200
    return streamMessage(3, '/chat/cut', {
        index,
        offset: index * 50,
        data: truncated ? '{"content":"A very long answer that was cut at 1 MiB'
            : long ? `{"content":"${'a long answer that does not fit into the request panel '.repeat(6)}"}`
            : `{"content":"token ${index}"}`,
        ...(truncated ? { truncated: true } : {})
    })
})

// Messages of the four streams, newest first like the real API
const streamMessages = [
    streamMessage(4, '/notifications', { index: 1, offset: 0, data: '{"message":"order created"}' }),
    ...evictedMessages,
    streamMessage(2, '/logs', { index: 2, offset: 51, data: '{"level":"warn","message":"slow"}' }),
    streamMessage(2, '/logs', { index: 1, offset: 3, data: '{"level":"info","message":"started"}' }),
    streamMessage(1, '/chat', { index: 3, offset: 205, data: '[DONE]' }),
    streamMessage(1, '/chat', { index: 2, offset: 102, data: '{"content":" world"}' }),
    streamMessage(1, '/chat', { index: 1, offset: 0, event: 'chunk', id: '1', retry: '3000', data: '{"content":"Hello"}' })
]

// Calls of the Petstore webhooks, newest first. A webhook call has no path and no client IP.
// 1: delivered, 2: receiver unreachable (no response), 3: response not matching the spec.
const webhookScript = 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8'
const webhookEvents = [
    {
        id: 'ee000003-0000-4000-8000-000000000003',
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', webhook: 'petUpdated', method: 'PUT' },
        time: '2023-02-14T11:03:00.000000+01:00',
        failure: { status: '500 Internal Server Error', reason: 'response status code 500 is not defined in the webhook petUpdated' },
        data: {
            request: {
                method: 'PUT',
                url: 'http://127.0.0.1:18081/pets/updated',
                contentType: 'application/json',
                body: '{"id":3,"name":"Fido"}'
            },
            response: {
                statusCode: 500,
                headers: { 'Content-Type': 'text/plain' },
                body: 'internal error',
                size: 14
            },
            duration: 41,
            script: webhookScript,
            error: 'response status code 500 is not defined in the webhook petUpdated'
        }
    },
    {
        id: 'ee000002-0000-4000-8000-000000000002',
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' },
        time: '2023-02-14T11:02:00.000000+01:00',
        failure: { status: 'Not delivered', reason: 'Post "http://127.0.0.1:18082/pets?source=mokapi": dial tcp 127.0.0.1:18082: connect: connection refused' },
        data: {
            request: {
                method: 'POST',
                url: 'http://127.0.0.1:18082/pets?source=mokapi',
                contentType: 'application/json',
                parameters: [
                    { name: 'source', type: 'query', value: '"mokapi"', raw: 'mokapi' }
                ],
                body: '{"id":2,"name":"Rex"}'
            },
            duration: 1003,
            script: webhookScript,
            error: 'Post "http://127.0.0.1:18082/pets?source=mokapi": dial tcp 127.0.0.1:18082: connect: connection refused'
        }
    },
    {
        id: 'ee000001-0000-4000-8000-000000000001',
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' },
        time: '2023-02-14T11:01:00.000000+01:00',
        data: {
            request: {
                method: 'POST',
                url: 'http://127.0.0.1:18081/pets?source=mokapi',
                contentType: 'application/json',
                parameters: [
                    { name: 'source', type: 'query', value: '"mokapi"', raw: 'mokapi' },
                    { name: 'X-Signature', type: 'header', value: '"abc"', raw: 'abc' }
                ],
                body: '{"id":1,"name":"Bella"}'
            },
            response: {
                statusCode: 200,
                headers: { 'Content-Type': 'application/json' },
                body: '{"received":true}',
                size: 17
            },
            duration: 27,
            script: webhookScript
        }
    }
]

// A response with 150 lines: the body of a request page is a source view with a maximum height
// (500px), so it scrolls inside the editor. Only reachable by its id, so that it doesn't change
// the counts of the event lists.
const longBody = JSON.stringify(Array.from({ length: 148 }, (_, id) => id), null, 1)
// Two invalid query parameters, each is checked and has its own violations
const invalidPetQuery = `parse query parameter 'status' failed: 1 validation error:
\t- /: value 'lost' does not match one in the enumeration [available, pending, sold] (enum)
parse query parameter 'limit' failed: 1 validation error:
\t- /: invalid type, expected integer but got string (type)`

export const eventsById = [
    {
        id: 'c0ffee00-0000-4000-8000-000000000002',
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: '/pet/findByStatus', method: 'GET' },
        time: '2023-02-13T07:01:00.000000+01:00',
        failure: { status: '500 Internal Server Error', reason: invalidPetQuery },
        data: {
            request: { method: 'GET', url: 'http://127.0.0.1:18080/pet/findByStatus?status=lost&limit=abc' },
            response: {
                statusCode: 500,
                headers: { 'Content-Type': 'text/plain; charset=utf-8' },
                body: invalidPetQuery,
                size: invalidPetQuery.length
            },
            duration: 0,
            clientIP: '127.0.0.1',
            error: invalidPetQuery,
            trace: [
                { kind: 'operation', method: 'GET', path: '/pet/findByStatus', operationId: 'findPetsByStatus' },
                { kind: 'request', error: invalidPetQuery }
            ],
            validationErrors: [
                { location: 'request.query.status', path: '', keyword: 'enum', message: "value 'lost' does not match one in the enumeration [available, pending, sold]" },
                { location: 'request.query.limit', path: '', keyword: 'type', message: 'invalid type, expected integer but got string' }
            ]
        }
    },
    {
        id: 'c0ffee00-0000-4000-8000-000000000001',
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: '/pet/findByStatus', method: 'GET' },
        time: '2023-02-13T07:00:00.000000+01:00',
        data: {
            request: { method: 'GET', url: 'http://127.0.0.1:18080/pet/findByStatus' },
            response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, body: longBody },
            duration: 12
        }
    }
]

export const events = [
    ...webhookEvents,
    ...petstoreEvents,
    ...overrideEvents,
    ...booksEvents,
    ...streamEvents,
    ...streamMessages
]
