---
title: Scripting HTTP with Mokapi
description: Use Mokapi Scripts to return a chosen response, change a generated one, return errors, delay responses, keep state across requests and share logic.
---
# Scripting HTTP with Mokapi

A Mokapi Script controls how your mocked HTTP API answers beyond the data Mokapi generates from the OpenAPI
specification. It can return a known response for one request, change single fields, answer with an error, delay
a response, remember what a client sent and run logic for every endpoint.

## Setup

The examples on this page share one OpenAPI specification and one script. The specification describes a small
pet API with two endpoints and a `Pet` schema.

```yaml tab=openapi.yml
openapi: 3.0.0
info:
  title: Pet Store
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /pet/{petId}:
    get:
      operationId: getPetById
      parameters:
        - name: petId
          in: path
          required: true
          schema:
            type: integer
      responses:
        '200':
          description: The pet
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Pet'
        '404':
          description: Pet not found
  /pet:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Pet'
      responses:
        '201':
          description: Pet created
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Pet'
components:
  schemas:
    Pet:
      type: object
      required: [name, photoUrls]
      properties:
        id:
          type: integer
        name:
          type: string
        photoUrls:
          type: array
          items:
            type: string
        status:
          type: string
          enum: [available, pending, sold]
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, delay } from 'mokapi'` at the top and move the code of every task into the one
`export default function()` that the script exports. Start Mokapi with the specification and the script:

```bash
mokapi openapi.yml script.js
```

Mokapi starts the HTTP server on `localhost:3000`.

A handler registered with `app.http()` runs for every request that matches its path and method. All matching
handlers run, ordered by `priority` and then by registration order. That's why the handlers of the tasks below
can share the same path, and each one only acts on its own pet ID. `app.http()` matches the path against the
OpenAPI specification: a handler for a path that isn't in the specification never runs, and Mokapi doesn't report
an error.

## Return a specific response

A handler for `GET /pet/{petId}` sets `response.data` for one pet. Every other ID still gets a generated
response. The path parameter has the type from the specification, so `request.path.petId` is a number.

```javascript
import { app } from 'mokapi'

export default function() {
    // A specific response for one pet, generated data for all others
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 12) {
            response.data = {
                id: 12,
                name: 'Garfield',
                photoUrls: ['https://example.com/garfield.png'],
                status: 'available'
            }
        }
    })
}
```

Request pet 12 and another pet:

```bash
curl http://localhost:3000/pet/12
curl http://localhost:3000/pet/13
```

Pet 12 is the scripted pet. Pet 13 is generated and differs with every request:

```json
{"id":12,"name":"Garfield","photoUrls":["https://example.com/garfield.png"],"status":"available"}
{"id":41420,"name":"Squirt","photoUrls":["http://www.primaryuser-centric.info/synergize"],"status":"sold"}
```

Mokapi validates a replaced `response.data` against the schema. That's why the pet contains the required
fields `name` and `photoUrls`.

If you prefer to address the endpoint by its `operationId`, `operation('getPetById', handler)` does the same
without the path and the method. See [HttpRouter](/docs/javascript-api/mokapi/app/http-router.md#operation).

## Change only part of the generated response

Mokapi fills `response.data` with generated data before your handler runs. To test one scenario, set the
fields that matter and keep the rest. This keeps the script short, and it keeps working when the schema gets
new properties.

```javascript
import { app } from 'mokapi'

export default function() {
    // Change only one field of the generated response
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 10) {
            response.data.name = 'Bello'
        }
    })
}
```

```bash
curl http://localhost:3000/pet/10
```

The name is `Bello`. `id`, `photoUrls` and `status` are generated:

```json
{"id":59952,"name":"Bello","photoUrls":["http://www.principalvisualize.name/synergize/web-readiness"],"status":"pending"}
```

## Return an error

Set `response.statusCode` to answer with an error. The status code must be defined in the specification, either
as its own response or as `default`. Here, `404` is defined without content.

```javascript
import { app } from 'mokapi'

export default function() {
    // An error for a specific request
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 999) {
            response.statusCode = 404
        }
    })
}
```

```bash
curl -i http://localhost:3000/pet/999
```

The response is `404 Not Found` with an empty body:

```
HTTP/1.1 404 Not Found
```

If the response for the new status code has content, call
[`response.rebuild()`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md) after setting the status code.
It generates valid data and headers for that response before you change single fields.

## Delay a response

`await delay()` holds back one response. Mark the handler as `async`. Other requests keep being answered while
this one waits.

```javascript
import { app, delay } from 'mokapi'

export default function() {
    // A slow response for one pet
    app.http().get('/pet/{petId}', async (request, response) => {
        if (request.path.petId === 5) {
            await delay('2s')
        }
    })
}
```

```bash
curl -w '\n%{time_total}s\n' http://localhost:3000/pet/5
```

The response arrives after two seconds:

```
{"id":94713,"name":"Gollum","photoUrls":["http://www.operationsstrategize.org/strategic/global/channels"]}
2.003417s
```

## Keep state across requests

A variable in your script lives as long as the script. In this example, `POST /pet` stores the pet and
`GET /pet/{petId}` returns it. Declare the variable inside `export default function()`, next to the handlers. The
state is gone when Mokapi reloads the script or restarts.

```javascript
import { app } from 'mokapi'

export default function() {
    // State across requests: POST stores the pet, GET returns it
    const pets = {}

    app.http().post('/pet', (request, response) => {
        pets[request.body.id] = request.body
        response.data = request.body
    })

    app.http().get('/pet/{petId}', (request, response) => {
        const pet = pets[request.path.petId]
        if (pet) {
            response.data = pet
        }
    })
}
```

Before the `POST`, pet 42 is generated. After it, `GET` returns the stored pet:

```bash
curl -X POST http://localhost:3000/pet -H 'Content-Type: application/json' -d '{"id": 42, "name": "Tom", "photoUrls": []}'
curl http://localhost:3000/pet/42
```

```json
{"id":42,"name":"Tom","photoUrls":[]}
{"id":42,"name":"Tom","photoUrls":[]}
```

## Share logic across endpoints

`use()` registers a handler for every path and method. Use it for logic that all endpoints need, such as a
header on every response.

```javascript
import { app } from 'mokapi'

export default function() {
    // A middleware for all endpoints
    app.http().use((request, response) => {
        response.headers['Cache-Control'] = 'no-store'
    })
}
```

```bash
curl -i http://localhost:3000/pet/13
curl -i http://localhost:3000/pet/999
```

Both responses, the generated pet and the `404`, carry the header:

```
HTTP/1.1 200 OK
Cache-Control: no-store
Content-Type: application/json
```

A middleware can also end the request early. `response.stopPropagation()` prevents all handlers that would
run after it, see [HttpResponse](/docs/javascript-api/mokapi/eventhandler/httpresponse.md). To read credentials
from `security` schemes or to return `401` for invalid ones, see
[Mocking OpenAPI Security Schemes](/docs/http/security.md).

## See it in the dashboard

Select a request in the request log and click **Full details** to open the full view of the request, see
[Request details](/docs/http/dashboard.md#request-details). The **Trace** section lists every step on the way to the
response, including each handler that ran, see [Trace](/docs/http/dashboard.md#trace). The same Trace is a sub
tab in the detail panel of the request log.

A handler step shows what it changed: in the Trace section a diff of the response before and after the handler,
in the detail panel a short summary such as `statusCode 200 → 404` and `data: 2 changes`. A handler that changed nothing is listed too, as `no changes`. Several of them in a row are grouped into one row that **Show** expands. For `GET /pet/12`, you see the handler from the
first task and the middleware with their changes. For `GET /pet/13`, the first handler shows `no changes`, which
tells you that it ran but its condition didn't match this pet. Use this to debug a handler that doesn't seem
to do anything.

Each handler lists its tags. Mokapi sets `name`, `file`, `fileKey` and `event` itself, and you can add your
own with the `tags` option, for example `app.http().get('/pet/{petId}', handler, { tags: { owner: 'pets' } })`.
See [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

To try a status code or a delay without writing a handler, use the **Override** section of the operation in the path view. **Show as
script** turns it into a script that you can keep, see
[Override an operation](/docs/http/dashboard.md#override-an-operation).

Requests that your handler sends with `mokapi/http` and webhooks appear in the Timeline. See [Timeline](/docs/get-started/dashboard.md#timeline).

A handler can also read another path of the same mock with `get()` from `mokapi/http`. Mokapi answers the call, see [Calls to your own API](/docs/javascript-api/mokapi-http/args.md#calls-to-your-own-api).

## Reference

- [HttpRouter](/docs/javascript-api/mokapi/app/http-router.md): `app.http()` with `get()`, `post()`, `use()` and `operation()`
- [HttpRoute](/docs/javascript-api/mokapi/app/http-route.md): `route()` to register several methods for one path
- [HttpRequest](/docs/javascript-api/mokapi/eventhandler/httprequest.md): `path`, `body`, `header` and `query` of the request
- [HttpResponse](/docs/javascript-api/mokapi/eventhandler/httpresponse.md): `data`, `statusCode`, `headers`, `rebuild()` and `stopPropagation()`
- [delay](/docs/javascript-api/mokapi/delay.md): delay a handler without blocking others
- [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md): `priority`, `track` and `tags` of a handler
- [`on('http')`](/docs/javascript-api/mokapi/on.md): the event handler API behind `app.http()`
