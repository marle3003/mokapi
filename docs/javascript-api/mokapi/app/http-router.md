---
title: HttpRouter
description: Register HTTP handlers by path, method or operationId, and add middleware with use().
---
# HttpRouter

`HttpRouter` registers HTTP handlers by path, method or OpenAPI operation.
Get one via `app.http()` or `app.api('My API').http()`.
For examples of what you can do with it, see [Scripting HTTP with Mokapi](/docs/http/scripting.md).

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Petstore').http()
        .get('/pets', (request, response) => {
            response.data = [{ id: 1, name: 'Bello' }]
        })
        .post('/pets', (request, response) => {
            response.statusCode = 201
        })
}
```

Handlers receive an [HttpRequest](/docs/javascript-api/mokapi/eventhandler/httprequest.md) and an
[HttpResponse](/docs/javascript-api/mokapi/eventhandler/httpresponse.md), the same as handlers
registered with [`on('http')`](/docs/javascript-api/mokapi/on.md).

``` box=info
Paths must match the **path template** of the OpenAPI specification, not the request URL.
Use `/pets/{petId}`, not `/v1/pets/123`.
```

## Methods

| Method                                          | Returns                                                     | Description                                                   |
|-------------------------------------------------|-------------------------------------------------------------|---------------------------------------------------------------|
| `get( path, handler, [opts] )`                  | `HttpRouter`                                                | Registers a handler for `GET` requests                        |
| `post( path, handler, [opts] )`                 | `HttpRouter`                                                | Registers a handler for `POST` requests                       |
| `put( path, handler, [opts] )`                  | `HttpRouter`                                                | Registers a handler for `PUT` requests                        |
| `patch( path, handler, [opts] )`                | `HttpRouter`                                                | Registers a handler for `PATCH` requests                      |
| `delete( path, handler, [opts] )`               | `HttpRouter`                                                | Registers a handler for `DELETE` requests                     |
| `head( path, handler, [opts] )`                 | `HttpRouter`                                                | Registers a handler for `HEAD` requests                       |
| `options( path, handler, [opts] )`              | `HttpRouter`                                                | Registers a handler for `OPTIONS` requests                    |
| `trace( path, handler, [opts] )`                | `HttpRouter`                                                | Registers a handler for `TRACE` requests                      |
| `query( path, handler, [opts] )`                | `HttpRouter`                                                | Registers a handler for `QUERY` requests                      |
| [`use( handler, [opts] )`](#use)                | `HttpRouter`                                                | Registers middleware that runs for all methods                |
| [`route( path )`](#route)                       | [HttpRoute](/docs/javascript-api/mokapi/app/http-route.md)  | Groups handlers for one path                                  |
| [`operation( operationId, handler, [opts] )`](#operation) | `HttpRouter`                                      | Registers a handler for an OpenAPI operation                  |
| [`send( path, item )`](#send)                   | `number`                                                    | Sends an item to the open feeds of a path                     |
| [`api( title )`](#api)                          | `HttpRouter`                                                | Returns a router scoped to the given API                      |

### Parameters

| Parameter      | Type     | Description                                                                                           |
|----------------|----------|-------------------------------------------------------------------------------------------------------|
| path           | string   | OpenAPI path template, e.g. `/pets/{petId}`                                                           |
| handler        | function | An [HttpEventHandler](/docs/javascript-api/mokapi/eventhandler/httpeventhandler.md)                   |
| opts (optional)| object   | [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md) such as `priority`, `track`, `tags` |

All methods except `send()` return the router, so calls can be chained.

## use

Registers a middleware handler that runs for **all** HTTP methods. Use it for shared logic
such as authentication checks, setting up request context or adding common headers.

Handlers of one script run in registration order, so register middleware **before** the method
handlers. The order between scripts is not defined. Use `priority` if middleware has to run before
handlers of another script.

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Petstore').http()
        .use((request, response) => {
            if (!request.header['Authorization']) {
                response.statusCode = 401
                response.stopPropagation() // no further handlers run
            }
        })
        .get('/pets', (request, response) => {
            response.data = []
        })
}
```

`request.header['Authorization']` is only set if the operation requires a [security scheme](/docs/http/security.md)
that uses it, or declares the header as a parameter. Otherwise it is `undefined`, even if the client sends it.
`stopPropagation()` ends all remaining handlers of the request, also those of other routes and scripts.

See [`response.stopPropagation()`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md) and
[`response.context`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md) for passing data from
middleware to later handlers.

## route

Returns an [HttpRoute](/docs/javascript-api/mokapi/app/http-route.md) for a single path. Use it to
register several methods for the same path without repeating it:

```javascript
app.api('Petstore').http()
    .route('/pets/{petId}')
        .get((request, response) => {
            response.data = { id: request.path.petId }
        })
        .delete((request, response) => {
            response.statusCode = 204
        })
```

## operation

Registers a handler for the operation with the given `operationId`. Since an `operationId`
identifies both path and method, no further scoping is needed. This is especially handy for
long paths with many parameters.

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Petstore').http()
        .operation('listPets', (request, response) => {
            response.data = [{ id: 1, name: 'Bello' }]
        })
        .operation('createPet', (request, response) => {
            response.statusCode = 201
            response.data = { id: 2, name: request.body.name }
        })
}
```

## send

```typescript tab=Definition
send(path: string, item: any): number
```

Sends an item to the open [notification feeds](/docs/http/streaming-responses.md#notification-feeds) of a path.
A feed is a streaming response that a handler kept open with
[`response.stream({ keepOpen: true })`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md#streaming).
Use `send()` outside the feed handler, for example in another request handler or in
[`every()`](/docs/javascript-api/mokapi/every.md).

| Parameter | Type   | Description                                                                                                        |
|-----------|--------|--------------------------------------------------------------------------------------------------------------------|
| path      | string | A path template such as `/users/{userId}/events` or a concrete path such as `/users/7/events`                      |
| item      | any    | The item, validated against the item schema of each feed, see [`HttpStream.send()`](/docs/javascript-api/mokapi/eventhandler/httpstream.md#send-value-) |

A template reaches all open feeds of that route. A concrete path reaches only the feeds opened with exactly that
path. Query parameters and the HTTP method of the feed are ignored. The path is relative to the server base path,
so for a server at `/api/v1`, use `/users/7/events`.

### Returns

| Type   | Description                                                      |
|--------|------------------------------------------------------------------|
| number | The number of feeds that received the item, `0` if none is open  |

`send()` is synchronous. It returns after Mokapi wrote the item to all feeds and waits for slow clients, up to
10 seconds per client.

### Errors

`send()` throws an error if:

- no route of the API matches the path, for example `no HTTP route matches /evnts in API 'Shop API'`
- the path matches routes of more than one API and the router has no API scope, for example
  `ambiguous HTTP route '/chat': specify the API`
- the API doesn't exist, for example `HTTP API 'bar' not found`
- the item is invalid for at least one of the feeds. No feed receives the item then.

``` box=warning
Without an API scope, exactly one API must have a route for the path. Use
`app.api('My API').http().send()` to avoid the ambiguity error.
```

### Example

```javascript
import { app } from 'mokapi'

export default function() {
    const http = app.api('Shop API').http()

    http.get('/users/{userId}/events', (request, response) => {
        response.stream({ keepOpen: true })
    })

    http.post('/users/{userId}/orders', (request, response) => {
        response.data = { id: 42 }
        http.send(`/users/${request.path.userId}/events`, { event: 'order.created', data: { id: 42 } })
    })
}
```

## api

Returns a new `HttpRouter` scoped to the given API title. This is equivalent to
[`app.api( title ).http()`](/docs/javascript-api/mokapi/app/api.md).

```javascript
app.http().api('Petstore').get('/pets', (request, response) => {
    response.data = []
})
```

## Custom HTTP Methods

Handlers for other HTTP methods, such as `PURGE`, can be registered by calling the method
name directly:

```javascript
app.http().purge('/cache', (request, response) => {
    response.statusCode = 200
})
```

``` box=warning
Because any method name is accepted, TypeScript cannot detect typos such as `app.http().gte()`.
```
