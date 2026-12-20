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
several handlers match the request, the stream closes after the last one has finished.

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

## HTTP log

The log entry in the dashboard contains the text that Mokapi sent, for example the SSE events or the JSON lines,
cut off at 1 MiB like other response bodies. The duration covers the whole stream. After a disconnect or an error
the entry contains what was sent until then. Mokapi writes the entry when the stream has ended, so a stream that
is still open doesn't show up yet.

### Events

Besides `body` and `size`, `response` in the log entry has an `events` list with one entry per item, in the order
Mokapi sent them. `body` and `size` stay as they are.

| Field    | Description                                                                                   |
|----------|-----------------------------------------------------------------------------------------------|
| `offset` | Milliseconds since Mokapi sent status code and headers                                        |
| `event`  | SSE only: the `event` field, if the event has one                                             |
| `id`     | SSE only: the `id` field, if the event has one                                                |
| `retry`  | SSE only: the `retry` field, if the event has one                                             |
| `data`   | SSE: the `data` lines joined with `\n`. JSONL, NDJSON and JSON-seq: the JSON text of the item without the line feed or `RS` |

Only the fields that are set appear in the list.

The request page (Response card) and the Response tab of the request log panel show the events in two views:

- **Events** (default) is a table with the columns `#`, `Offset` (for example `+102 ms`) and `Data`. If an SSE
  event in the stream has an `event` or `id` field, the columns `Event` and `Id` come after `Offset`. `Data` is
  shown on one line. Click a row to expand it. The expanded row shows JSON pretty-printed and, if the event has one, `retry`.
- **Raw** shows the body text as Mokapi sent it.

Mokapi lists events only as long as they fit into the 1 MiB body limit. After that, the table shows the hint
`Stream cut off at 1 MiB, later events are not logged`.
