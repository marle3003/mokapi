// Files of all providers for the Configs view, with the references between them and the three kinds
// of load errors. The URLs are written as the dashboard API returns them. The files of the services
// are in http.ts, kafka.ts and jobs.ts, /api/configs lists those too.

import type { MockConfig } from './dashboard-data'

type Ref = NonNullable<MockConfig['refs']>[number]

interface Details {
    // the time of day of the last update, on 2026-12-27
    at?: string
    refs?: MockConfig[]
    tags?: string[]
    error?: MockConfig['error']
}

let count = 0

function file(provider: string, url: string, data: string, { at = '08:00:00', refs, tags, error }: Details = {}): MockConfig {
    count++
    const path = url.split('?file=').pop()!.split('?')[0].split('&')[0]
    return {
        id: `cf000000-0000-4000-8000-${String(count).padStart(12, '0')}`,
        url,
        provider,
        time: `2026-12-27T${at}Z`,
        filename: path.split('/').pop()!,
        data,
        ...(refs ? { refs: refs.map(toRef) } : {}),
        ...(tags ? { tags } : {}),
        ...(error ? { error } : {}),
    }
}

function toRef({ id, url, provider, time }: MockConfig): Ref {
    return { id, url, provider, time }
}

function local(path: string, data: string, details?: Details) {
    return file('file', `file:///Users/anna/projects/shop/mocks/${path}`, data, details)
}

function git(path: string, data: string, details?: Details) {
    return file('git', `https://github.com/acme/api-specs.git?file=/${path}&ref=main`, data, { tags: ['main'], ...details })
}

const schema = `type: object
required:
  - id
properties:
  id:
    type: integer
    format: int64
  name:
    type: string
    example: doggie
`

function openApi(title: string, ref: string) {
    return `openapi: 3.0.4
info:
  title: ${title}
  version: 1.0.0
paths:
  /pet:
    get:
      responses:
        '200':
          description: Successful operation
          content:
            application/json:
              schema:
                $ref: '${ref}'
`
}

const script = `import { on } from 'mokapi'

export default function() {
    on('http', (request, response) => {
        response.statusCode = 200
    })
}
`

// shop: a specification and its schemas
const errorSchema = local('schemas/common/error.yaml', schema)
const money = local('schemas/common/money.yaml', schema)
const pet = local('schemas/pet.yaml', schema, { at: '10:00:00', refs: [errorSchema] })
const petstore = local('petstore.yaml', openApi('Swagger Petstore', 'schemas/pet.yaml'), { at: '10:12:00', refs: [pet, errorSchema] })

// a change that was not applied: line 17 misses its colon
const order = local('orders/schemas/order.yaml', schema, { refs: [money] })
const orders = local('orders/asyncapi.yaml', `asyncapi: 3.0.0
info:
  title: Kafka Orders
  version: 2.1.0
servers:
  local:
    host: localhost:9092
    protocol: kafka
channels:
  orders:
    address: shop.orders
    messages:
      placed:
        payload:
          $ref: 'schemas/order.yaml'
operations:
  receiveOrder
    action: receive
    channel:
      $ref: '#/channels/orders'
`, { at: '10:08:32', refs: [order], error: { message: "could not find expected ':'", line: 17, activeSince: '2026-12-27T10:02:11Z' } })

// never loaded, without a line and with a message of several lines
const inventory = local('inventory/openapi.yaml', `openapi: 3.0.4
paths: {}
`, { at: '09:40:00', error: { message: 'info.title is required\ninfo.version is required' } })

// never loaded, broken JSON with a line
const brokenJson = local('data/broken.json', `[
  { "id": 1, "name": "Rex" },
  { "id": 2 "name": "Luna" }
]
`, { at: '09:30:00', error: { message: "invalid character '\"' after object key:value pair", line: 3 } })

const pets = local('data/pets.json', `[{ "id": 1, "name": "Rex" }, { "id": 2, "name": "Luna" }]`)
const petLib = local('scripts/lib/pets.js', script, { refs: [pets] })
const petScript = local('scripts/pets.js', script, { at: '10:10:00', refs: [petLib] })
const placeOrders = local('scripts/place-orders.ts', `import { every } from 'mokapi'
import { find } from './lib/customers.js'

export default function() {
    every('10s', () => find())
}
`, { at: '10:13:00', error: { message: 'module ./lib/customers.js not found', line: 2 } })

// Git: enough files with long names that their folder is closed at first
const measurement = git('sensors/schemas/measurement.yaml', schema)
const sensors = git('sensors/mqtt.yaml', openApi('Temperature Sensors', 'schemas/measurement.yaml'), { refs: [measurement] })
const chat = git('chat/websocket.yaml', openApi('Chat', '../sensors/schemas/measurement.yaml'), { refs: [measurement] })
const longNames = ['CustomerRelationshipAccount', 'InvoiceLineItemAdjustment', 'SubscriptionRenewalPreview']
const crmSchemas = Array.from({ length: 14 }, (_, i) =>
    git(`crm/customer-accounts/schemas/${longNames[i % 3]}V${i + 1}Response.yaml`, schema))

// HTTP: a chain of folders, NPM: both forms of the URL of a package with a scope and one without
const crm = file('http', 'https://specs.example.com/v2/customer-relationship-management/openapi.json',
    '{"openapi":"3.0.4","info":{"title":"CRM API","version":"2.0.0"},"paths":{}}', { at: '09:00:00' })
const mailSpec = file('npm', 'npm://acme/mail-mocks/dist/mail.yaml?scope=@acme', 'mail: \'1.0\'\n')
const mailRules = file('npm', 'npm://mail-mocks/dist/mailbox-rules.js?scope=@acme', script)
const npmPetstore = file('npm', 'npm://petstore-mocks/openapi.yaml', openApi('Petstore', '#/components/schemas/Pet'))

const sensorScript = file('playground', 'playground:///sensors.js', script, { at: '09:50:00' })
const cliConfig = file('cli', 'cli://configs/0.json', '{"openapi":"3.0.4","info":{"title":"CLI","version":"1.0.0"}}')

// foo.json of http.ts references it
const foo2: MockConfig = {
    id: 'b6fea8ac-56c7-4e73-a9c0-6887640bdba8',
    url: 'file://foo2.json',
    provider: 'file',
    time: '2023-02-28T08:49:25.482366+01:00',
    filename: 'foo2.json',
    data: '{}',
}

export const configFiles: MockConfig[] = [
    petstore, pet, errorSchema, money, orders, order, inventory, brokenJson, pets, petLib, petScript, placeOrders,
    sensors, measurement, chat, ...crmSchemas,
    crm, mailSpec, mailRules, npmPetstore,
    sensorScript, cliConfig, foo2,
]
