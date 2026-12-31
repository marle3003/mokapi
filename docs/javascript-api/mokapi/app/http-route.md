---
title: HttpRoute
description: HttpRoute groups method handlers and middleware for one OpenAPI path in a Mokapi script. Use it to share auth checks across get, post and delete.
---
# HttpRoute

`HttpRoute` groups handlers for a single path. Get one via
[`router.route( path )`](/docs/javascript-api/mokapi/app/http-router.md#route).

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Petstore').http()
        .route('/pets/{petId}')
            .use((request, response) => {
                if (!request.header['Authorization']) {
                    response.statusCode = 401
                    response.stopPropagation() // get and delete will not run
                    return
                }
                response.context.user = request.header['Authorization']
            })
            .get((request, response) => {
                response.data = { id: request.path.petId, owner: response.context.user }
            })
            .delete((request, response) => {
                response.statusCode = 204
            })
}
```

`request.header['Authorization']` is only set if the operation requires a [security scheme](/docs/http/security.md)
that uses it, or declares the header as a parameter. Otherwise it is `undefined`, even if the client sends it.

## Methods

Unlike [HttpRouter](/docs/javascript-api/mokapi/app/http-router.md), the methods of `HttpRoute` take
no path, because the route already defines it.

| Method                        | Description                                                   |
|-------------------------------|---------------------------------------------------------------|
| `get( handler, [opts] )`      | Registers a handler for `GET` requests on this route          |
| `post( handler, [opts] )`     | Registers a handler for `POST` requests on this route         |
| `put( handler, [opts] )`      | Registers a handler for `PUT` requests on this route          |
| `patch( handler, [opts] )`    | Registers a handler for `PATCH` requests on this route        |
| `delete( handler, [opts] )`   | Registers a handler for `DELETE` requests on this route       |
| `head( handler, [opts] )`     | Registers a handler for `HEAD` requests on this route         |
| `options( handler, [opts] )`  | Registers a handler for `OPTIONS` requests on this route      |
| `trace( handler, [opts] )`    | Registers a handler for `TRACE` requests on this route        |
| `query( handler, [opts] )`    | Registers a handler for `QUERY` requests on this route        |
| `use( handler, [opts] )`      | Registers middleware that runs for all methods on this route  |

All of them return the route, so calls can be chained. [`send( item )`](#send) is the exception.

### Parameters

| Parameter       | Type     | Description                                                                                           |
|-----------------|----------|-------------------------------------------------------------------------------------------------------|
| handler         | function | An [HttpEventHandler](/docs/javascript-api/mokapi/eventhandler/httpeventhandler.md)                   |
| opts (optional) | object   | [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md) such as `priority`, `track`, `tags` |

## Middleware on a Route

Middleware registered with `use()` runs for every method on this route, and only on this
route. This makes it a good fit for path-specific logic such as loading a resource once and
sharing it with all method handlers via
[`response.context`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md).

```javascript
app.api('Petstore').http()
    .route('/pets/{petId}')
        .use((request, response) => {
            response.context.requestedAt = Date.now()
        })
        .get((request, response) => {
            response.data = { id: request.path.petId, requestedAt: response.context.requestedAt }
        })
```

## send

```typescript tab=Definition
send(item: any): number
```

Sends an item to the open [notification feeds](/docs/http/streaming-responses.md#notification-feeds) of this
route. It works like [`HttpRouter.send()`](/docs/javascript-api/mokapi/app/http-router.md#send) with the path of
the route: a route created with a template reaches all feeds of that route.

| Parameter | Type | Description                                                                 |
|-----------|------|-----------------------------------------------------------------------------|
| item      | any  | The item, validated against the item schema of each feed                    |

It returns the number of feeds that received the item, `0` if none is open, and throws the same errors as
`HttpRouter.send()`.

```javascript
import { app, every } from 'mokapi'

export default function() {
    const route = app.api('Shop API').http().route('/users/{userId}/events')

    every('30s', () => {
        const count = route.send({ event: 'ping', data: {} })
        console.log(`ping sent to ${count} feeds`)
    })
}
```

Custom HTTP methods such as `PURGE` can be registered the same way as on
[HttpRouter](/docs/javascript-api/mokapi/app/http-router.md#custom-http-methods):
`route('/cache').purge(handler)`.
