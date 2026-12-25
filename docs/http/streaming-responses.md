---
title: Streaming Responses (SSE, JSONL) with Mokapi
description: Mock streaming HTTP APIs with Server-Sent Events (SSE), JSONL and JSON-seq. Stream events from an OpenAPI spec or send them with a Mokapi Script.
---
# Streaming Responses (SSE, JSONL) with Mokapi

Mokapi can answer with a stream instead of a single response body: Server-Sent Events (SSE) and the JSON sequence
formats JSONL, NDJSON and JSON-seq. This is how LLM chat APIs send a completion token by token. Mokapi sends the
items one by one, flushes each of them to the client and closes the stream after the last one.

A response is a stream if its content type is one of these:

| Content type            | Item on the wire                                              |
|-------------------------|---------------------------------------------------------------|
| `text/event-stream`     | One event with the fields `event`, `id`, `retry` and `data`    |
| `application/jsonl`     | One JSON value per line                                       |
| `application/x-ndjson`  | One JSON value per line                                       |
| `application/json-seq`  | `RS` (0x1E), one JSON value, `LF` (RFC 7464)                  |

## Stream from the OpenAPI specification

Without a script, Mokapi streams items it takes from the specification. OpenAPI 3.2 describes one item of a
streaming response with `itemSchema` on the media type.

```yaml tab=openapi.yml
openapi: 3.2.0
info:
  title: Chat API
  version: 1.0.0
paths:
  /chat/completions:
    post:
      responses:
        '200':
          description: Streamed completion
          content:
            text/event-stream:
              itemSchema:
                type: object
                required: [data]
                properties:
                  event:
                    type: string
                  data:
                    type: string
                    contentMediaType: application/json
                    contentSchema:
                      $ref: '#/components/schemas/ChatChunk'
            application/jsonl:
              itemSchema:
                $ref: '#/components/schemas/ChatChunk'
components:
  schemas:
    ChatChunk:
      type: object
      required: [content]
      properties:
        content:
          type: string
        done:
          type: boolean
```

A request with `Accept: text/event-stream` gets five generated events, 100 ms apart:

```bash
curl -N -X POST http://localhost:8080/chat/completions -H "Accept: text/event-stream"
```

Each event has the fields from the item schema with random values and ends with an empty line. Because `data`
has a JSON `contentMediaType` and a `contentSchema`, Mokapi generates JSON from `contentSchema` for it, for example
`data: {"content":"Qr","done":true}`. See
[JSON inside a string](/docs/javascript-api/mokapi-faker/fake.md#json-inside-a-string) for the rules.

Mokapi picks the media type like for any other response, based on the `Accept` header of the request.

### Item schema in OpenAPI 3.0 and 3.1

`itemSchema` exists since OpenAPI 3.2. In a 3.0 or 3.1 document, Mokapi treats `schema` on a streaming media type
as the schema of one item, not of the whole body. If both are set, `itemSchema` wins. This rule applies to 3.2
documents as well.

```yaml
content:
  application/x-ndjson:
    schema:
      type: object
      properties:
        content:
          type: string
```

### Examples

Without an example, Mokapi generates five items from the item schema. You can define the items yourself:

- `example` is one item. If the value is an array, the array is still one item.
- `examples` are several items. Each entry is one item and Mokapi sends them in the order of declaration, one
  after the other. It does not pick one at random as it does for other responses.

```yaml
content:
  text/event-stream:
    itemSchema:
      type: object
      required: [data]
      properties:
        event: { type: string }
        data: { type: string }
    examples:
      first:
        value:
          event: chunk
          data: Hello
      second:
        value:
          event: chunk
          data: ' world'
      last:
        value:
          event: done
          data: '[DONE]'
```

The pause between two items is always 100 ms. You can't configure it, and the number of generated items is fixed
at five. Use a script if you need other values.

## Stream from a script

A script takes over the stream with [`response.stream()`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md).
It sends status code and headers right away and returns an
[`HttpStream`](/docs/javascript-api/mokapi/eventhandler/httpstream.md). `send()` writes one item and flushes it.
Use [`delay()`](/docs/javascript-api/mokapi/delay.md) between the items to pause.

This script answers the `/chat/completions` endpoint of the specification above like an LLM API:

```javascript tab=script.js
import { app, delay } from 'mokapi'

export default function() {
    app.api('Chat API').http()
        .post('/chat/completions', async (req, res) => {
            const stream = res.stream()
            for (const word of ['Hello', ' world', '!']) {
                stream.send({ event: 'chunk', data: { content: word } })
                await delay(100)
            }
            stream.send({ event: 'done', data: '[DONE]' })
        })
}
```

Mokapi closes the stream when the handler returns or, for an `async` handler, when its Promise resolves. If
several handlers match the request, the stream closes after the last one has finished. To keep it open, see
[Notification feeds](#notification-feeds).

The handler works the same in an `on('http', ...)` handler, because both use the same `HttpResponse`.

### Event fields

For `text/event-stream`, the item is an object with the fields `event`, `id`, `retry` and `data`. All of them are
optional unless your item schema requires them. Fields with a `null` value are left out.

A string `data` is written as is. If it has several lines, Mokapi writes one `data:` line per line:

```javascript
stream.send({ event: 'message', data: 'first line\nsecond line' })
```

```
event: message
data: first line
data: second line

```

Every event ends with an empty line.

### JSON in data

LLM APIs send JSON in `data`. In the specification, describe it as a string with a JSON `contentMediaType`
(subtype `json` or `+json`) and a `contentSchema`, as in the example above. Then you can pass an object as `data`:

```javascript
stream.send({ event: 'chunk', data: { content: 'Hello' } })
```

```
event: chunk
data: {"content":"Hello"}

```

Mokapi validates the object against `contentSchema` and writes it as compact JSON text. It then validates the
whole event against the item schema, so keywords like `maxLength` or `pattern` apply to the JSON text. An object
that doesn't match makes `send()` throw and Mokapi doesn't send the item. A string `data` is written as is and not
checked against `contentSchema`. The same applies to `data` in `example` and `examples`.

Without `contentSchema`, a `data` declared as `type: string` rejects an object. Send `JSON.stringify(...)` instead.
A `data` property without a type accepts any value and Mokapi writes non-string values as JSON.

### JSONL, NDJSON and JSON-seq

For the other streaming content types, the item is any JSON value that matches the item schema. Mokapi writes it
on its own line (`application/json-seq`: with the record separator in front, as RFC 7464 requires).

```javascript
const stream = res.stream()
stream.send({ content: 'Hello', done: false })
stream.send({ content: '', done: true })
```

### Status code and headers

Set them before you call `stream()`. Mokapi sends `Content-Type` of the selected media type, and for
`text/event-stream` also `Cache-Control: no-cache`. A header you set yourself wins.

After `stream()`, the response is already on its way. Mokapi ignores these changes and writes a warning to the
log:

| Change                                   | Warning                                              |
|------------------------------------------|------------------------------------------------------|
| `statusCode` changed                     | `response already streaming, statusCode change ignored` |
| `headers` changed                        | `response already streaming, headers change ignored`    |
| `rebuild()` called                       | `response already streaming, rebuild ignored`           |

Calling `stream()` a second time returns the same stream. `rebuild()` still works before `stream()`.

### Invalid items and errors

`send()` validates the item against the item schema. If it doesn't match, `send()` throws an error with the item
and the schema error, and Mokapi does not send the item. You can catch the error and send a valid one. If the
error is not caught, the handler ends, Mokapi logs the error and closes the stream. The client keeps the items it
already received.

`response.stream()` throws if the content type of the response does not support streaming:

```
response content type application/json does not support streaming
```

## response.data and response.body

For a streaming content type, `response.data` is `null`. If a handler sets it, Mokapi ignores the value and logs
the warning `response.data is ignored for text/event-stream, use response.stream()`.

A handler that doesn't call `stream()` still gets the generated stream, and the status code and headers it set
apply to it. To send a different body in one go, set `response.body`. Mokapi writes it as is, without validation
and without pauses.

## Client disconnect

If the client closes the connection, Mokapi stops writing. In a script, the next `send()` throws
`client closed the stream`. The same happens if the client doesn't read an item within 10 seconds. Catch the
error if the handler has to clean up, or let it end the handler.

## Script reload

If you change the script file while a stream is open, Mokapi reloads the script right away. The handler stops at
its pending `await delay()`, Mokapi closes the stream with the items sent so far and the client sees a normal end
of the stream. The log shows `unable to execute event handler: event loop stopped`, see
[delay()](/docs/javascript-api/mokapi/delay.md#script-reload).

## Notification feeds

A finite stream ends when the handler returns. Many APIs work differently: the client opens `GET /events` and
stays connected, and the server sends an event whenever something happens, for example when an order is created.
You mock this with `res.stream({ keepOpen: true })` and push the events with `send()` on the HTTP router.

```javascript tab=script.js
import { app, every } from 'mokapi'

export default function() {
    const http = app.api('Shop API').http()

    // the feed: stays open after the handler returns
    http.get('/users/{userId}/events', (req, res) => {
        res.stream({ keepOpen: true }).send({ event: 'hello', data: { userId: req.path.userId } })
    })

    // push to the feed of one user from another request
    http.post('/users/{userId}/orders', (req, res) => {
        res.data = { id: 42 }
        http.send(`/users/${req.path.userId}/events`, { event: 'order.created', data: { id: 42 } })
    })

    // push to all feeds of the route from a timer (the ping must be in the item schema, see "Keep a feed alive")
    every('30s', () => {
        const count = http.route('/users/{userId}/events').send({ event: 'ping', data: {} })
        console.log(`ping sent to ${count} feeds`)
    })
}
```

The feed handler works like `connect` for WebSocket. It can check the request, set the status code and headers
and send a first event. It works in `on('http', ...)` handlers as well. After the handler returns (or its Promise
resolves), the stream stays open. The handler can keep using its `stream` object, for example in `setTimeout`, as
long as the script is loaded. If the content type doesn't support streaming, `res.stream({ keepOpen: true })`
throws the same error as `res.stream()`.

If you call `stream()` a second time, you get the same stream. `keepOpen: true` in a later call turns a finite
stream into a feed. `keepOpen: false` doesn't turn a feed back into a finite stream.

### Push with send()

`send( path, item )` on [`HttpRouter`](/docs/javascript-api/mokapi/app/http-router.md#send) and
`send( item )` on [`HttpRoute`](/docs/javascript-api/mokapi/app/http-route.md#send) write the item to the open
feeds and return the number of feeds that received it. You can call them from any handler, from
[`every()`](/docs/javascript-api/mokapi/every.md) or from another script. Without open feeds, `send()` returns `0`.

The path decides which feeds receive the item:

| Path                               | Reaches                                      |
|------------------------------------|----------------------------------------------|
| Template, `/users/{userId}/events` | All open feeds of that route                 |
| Concrete, `/users/7/events`        | Only the feeds opened with exactly that path |

A path without parameters, such as `/events`, means the same in both readings. Query parameters and the HTTP
method of the feed don't matter. Paths are relative to the server base path, like the paths in the specification.
For a server at `/api/v1`, use `send('/users/7/events')`, not `send('/api/v1/users/7/events')`.

`send()` is synchronous. It returns after Mokapi wrote the item to all feeds and waits for slow clients, up to
10 seconds per client. The script's event loop is blocked during that time.

Mokapi validates and encodes the item for each feed against the media type and item schema of that feed, so one
client can get SSE and another JSONL. If the item is invalid for any of the feeds, `send()` throws the same error
as `stream.send()` and no feed receives the item.

`send()` also throws if no route of the API matches the path (for example
`no HTTP route matches /evnts in API 'Shop API'`) and, without an API scope, if routes of more than one API
match. Use `app.api('Shop API').http()` to avoid the second case.

### Send to one client

`send( path, item )` addresses feeds by path only. That is enough if the user is part of the path, as in
`/users/{userId}/events`. Many APIs identify the client differently: `GET /notifications` knows the user from the
`Authorization` header, `GET /events?topic=orders` from the query. All clients of such a feed share one path, so
`send()` can't pick one of them.

Within one script, you keep the stream objects yourself. The feed handler stores the stream in a `Map` under a key
from the request, and another handler sends to it:

```javascript tab=script.js
import { app } from 'mokapi'

export default function() {
    const http = app.api('Shop API').http()
    const feeds = new Map()

    http.get('/notifications', (req, res) => {
        const key = req.header['Authorization']
        if (!key) {
            res.statusCode = 401
            return
        }
        feeds.set(key, res.stream({ keepOpen: true }))
    })

    http.post('/orders', (req, res) => {
        const key = req.header['Authorization']
        try {
            feeds.get(key)?.send({ event: 'order.created', data: { id: 42 } })
        } catch (e) {
            feeds.delete(key) // client closed the stream
        }
        res.data = { id: 42 }
    })
}
```

`feeds.get(key)` is `undefined` if the user has no open feed, so `?.` skips the send. If the client has
disconnected, `send()` throws `client closed the stream`. The `catch` removes the entry. For a query like
`?topic=orders`, use `req.query['topic']` as the key. If one key can have several clients, store an array or a
`Set` of streams per key.

If the same key connects again, the new stream replaces the old one in the `Map`. The old feed stays open until its
client disconnects, but your script no longer sends to it.

`req.header` only contains headers that the specification defines. Mokapi doesn't pass other headers to the script.
`Authorization` comes from a security scheme of type `http` (`bearer` or `basic`) that the operation requires,
either in its own `security` or inherited from the top-level `security`. Any other header needs a header parameter,
and the key is the name as written in the specification. Mokapi doesn't reject a request without the
`Authorization` header, it only logs the missing credentials. `req.header['Authorization']` is then `undefined`,
so the feed handler above answers `401` instead of opening a feed.

```yaml tab=openapi.yml
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
paths:
  /notifications:
    get:
      security:
        - bearerAuth: []
      responses:
        '200':
          description: Notifications of the signed-in user
          content:
            text/event-stream:
              itemSchema:
                type: object
                required: [data]
                properties:
                  event: { type: string }
                  data: { type: object }
        '401':
          description: Missing credentials
  /orders:
    post:
      security:
        - bearerAuth: []
      responses:
        '200':
          description: Order created
          content:
            application/json:
              schema:
                type: object
```

For a custom header such as `X-Client-Id`, add it to the operation instead:

```yaml
parameters:
  - name: X-Client-Id
    in: header
    required: true
    schema:
      type: string
```

Then read it with `req.header['X-Client-Id']`.

Keeping streams in a `Map` has these limits:

- It works only within one script. Another script can't reach your `Map`.
- After a script reload, the `Map` is empty. The feeds stay open, and you can still reach them with
  `send( path, item )`, but not one client at a time until it connects again.
- Don't put stream objects into [`mokapi.shared`](/docs/javascript-api/mokapi/shared/overview.md). The `send()` of a stream
  belongs to the script that opened the feed and doesn't work when another script calls it.

### When a feed closes

A feed closes when:

- the client disconnects
- Mokapi stops
- a spec reload removes the route or the API of the feed. Feeds of other routes stay open.

A script reload doesn't close a feed. The feed lives in Mokapi, not in the script, so `send()` of the reloaded
script reaches it.

If the feed handler throws an error after `keepOpen: true`, the feed stays open. Mokapi logs the error and shows
it in the actions of the log entry.

A client that closes the connection is removed from the feed right away, because Mokapi cancels the request.
`send()` doesn't count it anymore. Only a peer that disappears without closing the connection, for example after
a network drop or when the laptop goes to sleep, is noticed on the next write that fails. Until then, `send()`
counts it.

### Keep a feed alive

A feed that stays silent for a while can be closed from the outside. A reverse proxy such as nginx closes a
connection after 60 seconds without data by default (`proxy_read_timeout`), and some clients give up after an idle
read timeout. APIs that have to deal with this define a ping event in their specification, for example
`event: ping`. To mock it, send exactly that event at an interval with [`every()`](/docs/javascript-api/mokapi/every.md):

```javascript tab=script.js
import { app, every } from 'mokapi'

export default function() {
    const http = app.api('Shop API').http()
    every('15s', () => {
        http.route('/users/{userId}/events').send({ event: 'ping', data: {} })
    })
}
```

Mokapi doesn't send pings by itself. The ping has to be part of the specification, because Mokapi validates it
like any other item against the item schema of each feed and `send()` throws if the schema doesn't allow it.
The item schema of the feed in the example above defines it next to the other events:

```yaml tab=openapi.yml
paths:
  /users/{userId}/events:
    get:
      parameters:
        - name: userId
          in: path
          required: true
          schema:
            type: string
      responses:
        '200':
          description: Events of a user
          content:
            text/event-stream:
              itemSchema:
                oneOf:
                  - type: object
                    required: [event, data]
                    properties:
                      event: { const: hello }
                      data:
                        type: object
                        properties:
                          userId: { type: string }
                  - type: object
                    required: [event, data]
                    properties:
                      event: { const: order.created }
                      data:
                        type: object
                        properties:
                          id: { type: integer }
                  - type: object
                    required: [event, data]
                    properties:
                      event: { const: ping }
                      data: { type: object }
```

The ping shows up in the [HTTP log](#http-log) like every other event. For `application/jsonl`,
`application/x-ndjson` and `application/json-seq` there are no comment lines, so a ping is always an item that
the item schema has to allow.

## HTTP log

The log entry in the dashboard contains the text that Mokapi sent, for example the SSE events or the JSON lines,
cut off at 1 MiB like other response bodies. The duration covers the whole stream. After a disconnect or an error
the entry contains what was sent until then. Mokapi writes the entry when the stream starts and keeps it up to
date, so a stream that is still open already shows up with `open` instead of a duration. The dashboard lists streams
in the [Streaming sub tab](/docs/http/dashboard.md#streaming).

The entry of a [notification feed](#notification-feeds) stays open until the feed closes. Mokapi adds every
pushed event to it. The dashboard shows `open` in the request list and on the request page, and the duration is
set when the feed closes.

### Events

Besides `body` and `size`, `response` in the log entry has an `eventCount` field with the number of items
Mokapi sent, including the ones that are no longer kept. `body` and `size` stay as they are.

Mokapi stores every item as its own event, a stream message, next to the request event. A message has the
following data, in the order Mokapi sent them:

| Field       | Description                                                                                   |
|-------------|-----------------------------------------------------------------------------------------------|
| `index`     | Number of the item in its stream, starting with 1                                             |
| `offset`    | Milliseconds since Mokapi sent status code and headers                                        |
| `event`     | SSE only: the `event` field, if the event has one                                             |
| `id`        | SSE only: the `id` field, if the event has one                                                |
| `retry`     | SSE only: the `retry` field, if the event has one                                             |
| `data`      | SSE: the `data` lines joined with `\n`. JSONL, NDJSON and JSON-seq: the JSON text of the item without the line feed or `RS` |
| `truncated` | `true` if `data` was cut off at 1 MiB                                                         |

Only the fields that are set appear in the message. The traits of a message are `namespace=http`, `name`,
`path`, `method`, `type=stream-message` and `streamId`, the ID of the request event. HTTP request events have
`type=request`.

The request page (**Body** section, below the **Response** section) and the Response tab of the request log panel show the
messages in two views:

- **Events** (default) is a table, newest message first and in pages. The request page shows the columns `#`,
  `Offset` (for example `+102 ms`), `Event`, `Id` and `Data`. `Event` and `Id` appear for every SSE stream, and
  stay empty for events that have no such field. The detail panel of the request log is narrower and shows only
  `Event` and `Data` for SSE, and only `Data` for other stream types. `Data` is shown without its line breaks,
  and a message that was cut off at 1 MiB is marked as truncated. Click a row to expand it. The expanded row shows
  `Retry` if the event has one and the data, JSON pretty-printed; in the side panel it also shows `#`, `Offset`
  and `Id`.
- **Raw** shows the body text as Mokapi sent it.

<img src="/docs/http/dashboard-stream-events.png" width="700" alt="The request log with the request GET /v2/store/order/2/events selected and the Events view of the Response tab showing four status events newest first with their event name and data, the oldest row expanded with its number, offset, id, retry value and JSON data" />

If Mokapi dropped messages of the stream, the Events view shows a line like
`1200 events sent, the oldest 1170 are no longer kept`.

A select above the table switches between **Newest first** (default) and **Oldest first**. The browser remembers the
choice like the page size, and switching goes back to page 1.

### Keeping messages

Mokapi keeps the messages of all streams of a path in one store per path. When the store is full, it drops the
oldest message of the path, whichever stream it belongs to. The store holds 1000 messages by default. Change the
number with `streamSize` in the event store of the API, for example:

```yaml
event:
  store:
    default:
      streamSize: 2000
```

Each message is kept up to 1 MiB, so a path can use up to `streamSize` x 1 MiB of memory. `size` and `streamSize`
fall back separately to the `default` entry, and then to the built-in values 100 and 1000. The flags are `--event-store-default-stream-size` and `--event-store-<name>-stream-size`, the environment variable
is `MOKAPI_EVENT_STORE_DEFAULT_STREAM_SIZE`.

Messages don't appear in the request log, in the request counts or in the search. You can read them from the
[dashboard API](/docs/configuration/dashboard-api.md#stream-messages) and, with `getEvent`, from the MCP server.
