---
title: HttpResponse
description: HttpResponse is an object that is used to construct the HTTP response in an HttpEventHandler.
---
# HttpResponse

`HttpResponse` is an object passed to an
[`HttpEventHandler`](/docs/javascript-api/mokapi/eventhandler/httpeventhandler.md).
It is used to define the outgoing HTTP response, including status code, headers,
and response body.

## Properties

| Name       | Type   | Description                                                                  |
|------------|--------|------------------------------------------------------------------------------|
| statusCode | number | HTTP status code used to select the OpenAPI response definition              |
| headers    | object | Response headers. Headers not in the spec are sent as is                     |
| body       | string | Raw response body. Takes precedence over `data`                              |
| data       | any    | Response data that will be encoded according to the OpenAPI response schema  |
| context    | object | Request-scoped store shared by all handlers that run for the request         |

## Methods

| Name                             | Description                                                      |
|----------------------------------|------------------------------------------------------------------|
| rebuild(statusCode, contentType) | Rebuilds the HTTP response                                       |
| stream( [opts] )                 | Takes over the response as a stream, see [Streaming](#streaming) |
| stopPropagation()                | Prevents all remaining handlers of the request from running      |

## Sharing Data Between Handlers

`context` and `stopPropagation()` are designed for handlers registered with the
[`app`](/docs/javascript-api/mokapi/app/overview.md) routers. A middleware registered with `use()`
can check a condition, store data in `context` for the following handlers, or stop the
pipeline. Values in `context` only live for the current request. `context` belongs to the response of the
request, so every handler sees it, whichever route, router or script registered it.

`stopPropagation()` sets a flag that Mokapi checks after each handler. No further handler runs for the
request. This includes every other handler that matches it: handlers of the route, `use()` on the router and
`on('http')`, whichever script registered them. The order between scripts is not defined, so give a guard that
protects handlers of other scripts a higher [`priority`](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

The example reads `request.header['Authorization']`. Mokapi only sets it if the operation requires a
[security scheme](/docs/http/security.md) that uses it, or declares the header as a parameter. Otherwise it is `undefined`,
even if the client sends the header.

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Petstore').http()
        .route('/pets/{petId}')
            .use((request, response) => {
                if (!request.header['Authorization']) {
                    response.statusCode = 401
                    response.stopPropagation() // the get handler will not run
                    return
                }
                response.context.user = request.header['Authorization']
            })
            .get((request, response) => {
                response.data = { id: request.path.petId, owner: response.context.user }
            })
}
```

## Example

The following example demonstrates how to construct an HTTP response inside an
HTTP event handler.

```javascript
import { on } from 'mokapi'

export default function() {
    on('http', (request, response) => {
        response.statusCode = 200
        response.headers = {
            'Content-Type': 'application/json'
        }
        response.data = {
            message: 'Hello World'
        }
    })
}
```

## Default Response Generation

Mokapi automatically generates a valid HTTP response based on the OpenAPI
specification.

- The HTTP status code is automatically selected as the **first successful
  response (`200–299`) defined in the OpenAPI specification**, in the order they appear
- The response data is generated with valid example data according to the schema
  defined for the selected status code.
- Response headers defined in the OpenAPI specification are also generated with
  valid values

For example, if the OpenAPI specification defines a `201` response before a
`200` response, Mokapi selects `201` and generates the response body and headers
based on the schema defined for that status code.

This behavior ensures that every response is valid according to the OpenAPI
definition, even if the event handler does not explicitly modify the response.

## Body vs Data

Use body to return a raw response body without OpenAPI encoding and validating.

Use data to return structured data that should be validated and encoded
according to the OpenAPI response definition

If both body and data are set, body takes precedence

## Streaming

For the content types `text/event-stream`, `application/jsonl`, `application/x-ndjson` and
`application/json-seq`, a handler can send the response item by item:

```typescript tab=Definition
stream(opts?: { keepOpen?: boolean }): HttpStream
```

| Parameter       | Type    | Description                                                                            |
|-----------------|---------|----------------------------------------------------------------------------------------|
| opts (optional) | object  | `keepOpen` (boolean, default `false`): keep the stream open after the handler returned |

`stream()` sends the status code and headers to the client and returns an
[`HttpStream`](/docs/javascript-api/mokapi/eventhandler/httpstream.md). Its `send()` method writes one item and
flushes it. Calling `stream()` again returns the same stream. Without `keepOpen`, the stream ends when the handler
returns.

```javascript
import { app, delay } from 'mokapi'

export default function() {
    app.api('Chat API').http()
        .post('/chat/completions', async (req, res) => {
            const stream = res.stream()
            stream.send({ event: 'chunk', data: 'Hello' })
            await delay(100)
            stream.send({ data: '[DONE]' })
        })
}
```

### Keep the stream open

With `keepOpen: true`, the stream is a notification feed. It stays open after the handler returns or its Promise
resolves, until the client disconnects, Mokapi stops, or a spec reload removes the route or its API. Push items
with [`HttpRouter.send()`](/docs/javascript-api/mokapi/app/http-router.md#send) or
[`HttpRoute.send()`](/docs/javascript-api/mokapi/app/http-route.md#send). A later `stream({ keepOpen: true })`
call turns a finite stream into a feed, `keepOpen: false` doesn't turn a feed back.
`keepOpen` must be a boolean, otherwise `stream()` throws `keepOpen must be a boolean`.

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Shop API').http()
        .get('/users/{userId}/events', (req, res) => {
            res.stream({ keepOpen: true }).send({ event: 'hello', data: { userId: req.path.userId } })
        })
}
```

See [Notification feeds](/docs/http/streaming-responses.md#notification-feeds) for the details.

### Errors and limits

`stream()` throws `response content type application/json does not support streaming` for any other content
type. Set `statusCode` and `headers` before you call it: later changes and `rebuild()` calls are ignored with a
warning. `response.data` is ignored for streaming content types. See
[Streaming Responses](/docs/http/streaming-responses.md) for all details.

## Rebuilding a Response

When changing the HTTP status code or content type, the existing response data
and headers may no longer match the OpenAPI specification.

To address this, `HttpResponse` provides a helper function:

```typescript tab=Definition
rebuild(statusCode?: number, contentType?: string): void
```

This function rebuilds the entire HTTP response using the OpenAPI response
definition for the given status code and content type.

### What rebuild does

Calling rebuild will:
- Select the matching response definition from the OpenAPI specification 
- Set response.statusCode to the provided value 
- Generate valid response data based on the response schema 
- Generate valid response headers defined in the specification 
- Replace previously generated response data and headers
- Clear `body` and any `data` you set before, including data meant for a stream. A `body` you set earlier no longer replaces the generated data

This ensures the response remains valid after changing the status code.

### When to Use rebuild

Use rebuild when:
- You change the response status code 
- You want to switch to a different response definition 
- You want Mokapi to regenerate valid example data and headers

You do not need to call rebuild if you only modify fields within the
already generated response.data.

### Example: Changing the Status Code Safely

```javascript
import { on } from 'mokapi'

export default function() {
    on('http', (request, response) => {
        if (request.path.petId === 10) {
            // Switch to a different OpenAPI response
            response.rebuild(404, 'application/json')

            // Modify only what matters
            response.data.message = 'Pet not found'
        }
    })
}
```

### Parameter Defaults

- If `statusCode` is not provided, Mokapi selects the OpenAPI `default` response.
- If `contentType` is not provided, Mokapi chooses it based on the `Accept` header of the request,
  like for a normal response. If nothing matches, Mokapi uses a content type that the selected response
  defines. Without an `Accept` header, or with `*/*`, it picks a random one of the defined types.
  Pass `contentType` if you need a fixed one.
- If the response defines the range `application/*`, Mokapi uses `application/json`. If the schema is a string, it
  uses a random type of the range and sends the string without JSON quotes. If `Accept` names a concrete type,
  Mokapi uses that type.

### Error handling

If `response.rebuild()` throws an error, and it is not caught, the current event
handler is skipped and no response modifications from that handler are applied.

```javascript
import { on } from 'mokapi'
import { read, writeString } from 'mokapi/file'

export default function() {
    on('http', (request, response) => {
        let data = []
        try {
            const s = read('./data.json');
            data = JSON.parse(s)
        } catch {}
        data.push({ request, response })
        writeString('./data.json', JSON.stringify(data))
    }, { priority: -1 })
}
```