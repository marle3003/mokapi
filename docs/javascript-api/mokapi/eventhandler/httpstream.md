---
title: HttpStream
description: HttpStream sends the items of a streaming HTTP response one by one, for example Server-Sent Events (SSE) or JSON lines, from an event handler.
---
# HttpStream

`HttpStream` writes the items of a streaming HTTP response one by one. You get it from
[`response.stream()`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md) in an
[`HttpEventHandler`](/docs/javascript-api/mokapi/eventhandler/httpeventhandler.md). See
[Streaming Responses](/docs/http/streaming-responses.md) for the specification side and the formats.

## Methods

| Name          | Description                                                   |
|---------------|---------------------------------------------------------------|
| send( value ) | Validates, encodes, writes and flushes one item to the client |

## send( value )

```typescript tab=Definition
send(value: any): void
```

| Parameter | Type | Description                                                                                     |
|-----------|------|-------------------------------------------------------------------------------------------------|
| value     | any  | The item. It must match the item schema (`itemSchema`, or `schema` if there is no `itemSchema`) |

The encoding depends on the content type of the response:

| Content type                                | Written to the client                                                               |
|---------------------------------------------|-------------------------------------------------------------------------------------|
| `text/event-stream`                         | An event from the fields `event`, `id`, `retry` and `data`, ends with an empty line |
| `application/jsonl`, `application/x-ndjson` | The JSON value and a line feed                                                      |
| `application/json-seq`                      | A record separator (0x1E), the JSON value and a line feed                           |

For `text/event-stream`, a string `data` is written as is, one `data:` line per line of text. Any other value is
written as JSON if the schema of `data` allows it. If `data` is a string with a JSON `contentMediaType` and a
`contentSchema`, an object is validated against `contentSchema` and written as JSON text. Without `contentSchema`,
a `data` declared as `type: string` rejects an object, see
[JSON in data](/docs/http/streaming-responses.md#json-in-data).

## Returns

`send()` returns `undefined`.

## Errors

`send()` throws an error in these cases. You can catch it with `try ... catch`.

| Message                                                                   | Cause                                                                                              |
|---------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------|
| `HTTP body marshalling failed.` followed by the item and the schema error | The item doesn't match the item schema. Mokapi doesn't send it and the stream stays open           |
| `client closed the stream`                                                | The client disconnected, the client didn't read the item within 10 seconds or the stream is closed |

## Example

```javascript
import { app, delay } from 'mokapi'

export default function() {
    app.api('Chat API').http()
        .post('/chat/completions', async (req, res) => {
            const stream = res.stream()
            try {
                for (const word of ['Hello', ' world']) {
                    stream.send({ event: 'chunk', data: { content: word } })
                    await delay(100)
                }
                stream.send({ data: '[DONE]' })
            } catch (e) {
                console.log(e.message) // for example: client closed the stream
            }
        })
}
```

## When the stream closes

Mokapi closes the stream when the handler returns or its Promise resolves. If the handler opened the stream with
[`response.stream({ keepOpen: true })`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md#keep-the-stream-open),
it stays open instead. It closes when the client disconnects, Mokapi stops, or a spec reload removes its route or
API. A script reload doesn't close it. After it closed, `send()` throws `client closed the stream`.

Push items to a stream that is still open from another handler with
[`HttpRouter.send()`](/docs/javascript-api/mokapi/app/http-router.md#send).
