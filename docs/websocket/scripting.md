---
title: Scripting WebSocket with Mokapi
description: Use Mokapi Scripts to welcome clients, reply to a sender, broadcast to a room, push messages on a schedule and handle invalid messages in a WebSocket mock.
---
# Scripting WebSocket with Mokapi

A Mokapi Script controls what your mocked WebSocket server does beyond what the AsyncAPI specification
describes. It can greet a new client, answer the sender of a message, broadcast to the clients of a room
and push messages when something happens.

## Setup

The examples on this page share one AsyncAPI specification, one OpenAPI specification and one script.
The AsyncAPI specification defines two channels: `/chat/{roomId}` for a chat room and `/updates` for
messages that the server pushes.

```yaml tab=asyncapi.yml
asyncapi: 3.0.0
info:
  title: Chat Service
  version: 1.0.0
servers:
  mokapi:
    host: localhost:8765
    protocol: ws
defaultContentType: application/json
channels:
  chat:
    address: /chat/{roomId}
    parameters:
      roomId:
        description: The chat room
    messages:
      chatMessage: { $ref: '#/components/messages/chatMessage' }
  updates:
    address: /updates
    messages:
      update: { $ref: '#/components/messages/update' }
operations:
  sendChatMessage:
    action: send
    channel: { $ref: '#/channels/chat' }
  receiveChatMessage:
    action: receive
    channel: { $ref: '#/channels/chat' }
  sendUpdate:
    action: send
    channel: { $ref: '#/channels/updates' }
components:
  messages:
    chatMessage:
      payload:
        type: object
        required: [user, text]
        properties:
          user: { type: string }
          text: { type: string }
    update:
      payload:
        type: object
        required: [symbol, price]
        properties:
          symbol: { type: string, enum: [ACME, INIT, UMBR] }
          price: { type: number, minimum: 1, maximum: 500 }
```

```yaml tab=openapi.yml
openapi: 3.0.0
info:
  title: Update Gateway
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /updates:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                symbol: { type: string }
                price: { type: number }
      responses:
        '204':
          description: Update pushed to the WebSocket clients
        '422':
          description: The update is not valid for the channel
          content:
            text/plain:
              schema:
                type: string
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, every } from 'mokapi'` at the top and move the code of every task into the one
`export default function()` that the script exports. Start Mokapi with both specifications and the script:

```bash
mokapi asyncapi.yml openapi.yml script.js
```

Mokapi starts the WebSocket server on `localhost:8765` and the HTTP server on `localhost:3000`. The commands
use [websocat](https://github.com/vi/websocat) as the WebSocket client. It prints every message it receives
and reads the messages to send from standard input.

## Welcome a new client

A `connect` handler runs when a client opens a connection. `event.reply()` sends a message to this client
only. The channel parameters are in `event.channel.params`, so the message can name the room.

```javascript
import { app } from 'mokapi'

export default function() {
    app.websocket().channel('/chat/{roomId}')
        // A new client gets a welcome message
        .connect((event) => {
            const room = event.channel.params['roomId']
            console.log(`Client joined ${room}`)
            event.reply({ user: 'server', text: `Welcome to ${room}` })
        }, { tags: { feature: 'welcome' } })
}
```

The handler logs a line and sets a tag, so it shows up in the dashboard (see below). Connect a client to the
room `lobby`:

```bash
websocat ws://localhost:8765/chat/lobby
```

The client receives the welcome message:

```
{"user":"server","text":"Welcome to lobby"}
```

## Reply to the sender

A `message` handler runs for every message that a client sends. `event.reply()` answers only the client
that sent the message, the other clients in the room get nothing. This fits a request and response, for
example an acknowledgement. Here the message `/ping` is answered with `pong`.

```javascript
import { app } from 'mokapi'

export default function() {
    app.websocket().channel('/chat/{roomId}')
        .message((event) => {
            console.log(`${event.message.user}: ${event.message.text}`)
            // /ping is answered to the sender only
            if (event.message.text === '/ping') {
                event.reply({ user: 'server', text: 'pong' })
                return
            }
            // everything else goes to all clients in the room
            event.broadcast(event.message)
        }, { tags: { feature: 'chat' } })
}
```

The handler returns after the reply, so `/ping` isn't broadcast. The next task explains the last line.

Open two clients in the room `lobby`, one in each terminal:

```bash
websocat ws://localhost:8765/chat/lobby
```

Type this message in the first terminal and press Enter:

```json
{"user":"alice","text":"/ping"}
```

The first client gets the answer after its welcome message:

```
{"user":"server","text":"Welcome to lobby"}
{"user":"server","text":"pong"}
```

The second client prints only its own welcome message.

## Broadcast to a room

`event.broadcast()` sends a message to all clients on the same path, including the sender. A client in
another room, which is another path, doesn't receive it. The `message` handler above broadcasts everything
except `/ping`.

A `close` handler runs when a connection ends. This one tells the other clients in the room that someone left.

```javascript
import { app } from 'mokapi'

export default function() {
    app.websocket().channel('/chat/{roomId}')
        // The other clients learn that someone left
        .close((event) => {
            const room = event.channel.params['roomId']
            console.log(`Client left ${room}`)
            event.broadcast({ user: 'server', text: `Someone left ${room}` })
        }, { tags: { feature: 'leave' } })
}
```

Open a client for Bob in the room `lobby` and one for Carol in the room `kitchen`:

```bash
websocat ws://localhost:8765/chat/lobby
```

```bash
websocat ws://localhost:8765/chat/kitchen
```

Open a third client in `lobby` for Alice and send a message:

```bash
websocat ws://localhost:8765/chat/lobby
```

```json
{"user":"alice","text":"Hello everyone"}
```

Alice and Bob receive the message. Carol in the kitchen gets nothing but her welcome message:

```
{"user":"server","text":"Welcome to lobby"}
{"user":"alice","text":"Hello everyone"}
```

When Alice closes her client with Ctrl+C, Bob receives the leave notice:

```
{"user":"server","text":"Someone left lobby"}
```

## Push messages periodically

A job pushes a message on a schedule, for example to simulate a price feed. `every()` runs immediately and
then once per interval. `app.websocket().send()` sends the message to all clients that are connected to the
channel. Without a message, Mokapi generates one that matches the schema.

```javascript
import { app, every } from 'mokapi'

export default function() {
    // A job pushes a generated update to all clients every 10 seconds
    every('10s', () => {
        app.websocket().send('/updates')
    })
}
```

Connect a client to the channel:

```bash
websocat ws://localhost:8765/updates
```

The client receives a new message every 10 seconds. The values differ each time:

```
{"symbol":"UMBR","price":409.63}
{"symbol":"UMBR","price":495.57}
```

## Push a message on an HTTP request

An HTTP endpoint of your script pushes a message to the clients of a channel. This is useful when your
application under test reacts to events that another system would normally send. `app.http()` matches the
path against the OpenAPI specification, so `POST /updates` must exist there.

```javascript
import { app } from 'mokapi'

export default function() {
    // An HTTP request pushes its body as an update. send() validates the message for
    // every connected client and throws if it is invalid
    app.http().post('/updates', (req, res) => {
        try {
            app.websocket().send('/updates', req.body)
            res.statusCode = 204
        } catch (e) {
            res.statusCode = 422
            res.data = e.message
        }
    })
}
```

With a client connected to `/updates`, send a request from another terminal:

```bash
curl -i -X POST http://localhost:3000/updates -H 'Content-Type: application/json' -d '{"symbol":"ACME","price":42.5}'
```

The request returns `204 No Content`:

```
HTTP/1.1 204 No Content
```

The client receives the message:

```
{"symbol":"ACME","price":42.5}
```

The `try` and `catch` in the handler are explained in the next task.

## Invalid messages

Mokapi validates every message against the AsyncAPI specification. What happens to an invalid message
depends on who sent it.

### A client sends an invalid message

Mokapi logs the message as invalid and closes the connection with the close code `1003` (unsupported data).
The close reason holds the validation error. Connect with `websocat -v`, which also prints the close frame, and
send a message without `text`:

```bash
echo '{"user":"alice"}' | websocat -v ws://localhost:8765/chat/lobby
```

Among the log lines of websocat, you find the close code and the reason:

```
{"user":"server","text":"Welcome to lobby"}
[INFO  websocat::ws_peer] Received WebSocket close message (code 1003, reason "Validation error count 1:
	- #/required: required properties are missing: text")
```

Without `-v`, websocat prints only the welcome message and exits.

### A script sends an invalid message

A script can't send an invalid message. `app.websocket().send()` validates the message and throws an error,
which the script can catch. The validation error is in `e.message`. The handler from the
previous task answers such a request with `422` and the validation error as text:

```javascript
try {
    app.websocket().send('/updates', req.body)
    res.statusCode = 204
} catch (e) {
    res.statusCode = 422
    res.data = e.message
}
```

Connect a client to `/updates`, then send an update without `price`:

```bash
curl -i -X POST http://localhost:3000/updates -H 'Content-Type: application/json' -d '{"symbol":"ACME"}'
```

The request fails and the client receives nothing:

```
HTTP/1.1 422 Unprocessable Entity
Content-Type: text/plain; charset=utf-8

Validation error count 1:
	- #/required: required properties are missing: price
```

`send()` validates the message for each connected client. With no client connected, nothing is validated and
the same request returns `204`. `event.broadcast()`, `event.reply()` and `event.client.send()` throw an error
you can catch in the same way, and the validation error is in `e.message` as well, for example
`Validation error count 1: ...`. Without a `catch`, the handler fails and the dashboard shows the error on the
handler. Either way, the invalid message isn't sent to the client and the connection stays open.

## See it in the dashboard

Every message that a client or your script sends appears in the message log, see
[Message log](/docs/websocket/dashboard.md#message-log). Select a message and open the **Details** sub tab to see
which event handlers ran for it, see [Message details](/docs/websocket/dashboard.md#message-details). For a
message that a client sent to `/chat/{roomId}`, the `message` handler is listed with its log line, such as
`alice: Hello everyone`, and its tag `feature: chat`. Mokapi sets some tags itself, such as the event type, and
you add your own with the `tags` option, see [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

The `connect` and `close` handlers don't belong to a message. They appear on the Connect and Close rows of the
**Connection Requests** table in the view of a client, see
[Connection request log](/docs/websocket/dashboard.md#connection-request-log) and
[Request details](/docs/websocket/dashboard.md#request-details). The welcome handler has the tag
`feature: welcome`, the leave handler the tag `feature: leave`.

Messages that `send()` pushed, such as the periodic update and the one from the HTTP request, have a **Script**
field in the details that links to the script. Messages from `reply` and `broadcast` have none. The message
that a client sent without `text` is listed with the **Invalid** badge, and the **Validation** sub tab shows
the error. So does the invalid update from the HTTP request, which also links to the script. An invalid message
from `reply` or `client.send` is logged the same way, but the client doesn't receive it.

Jobs, such as the one that pushes the updates, have their own log, see
[Jobs](/docs/get-started/dashboard.md#jobs).

Messages that a handler sends are listed in the Timeline below the event that caused them. See [Timeline](/docs/get-started/dashboard.md#timeline).

## Reference

- [WebsocketRouter](/docs/javascript-api/mokapi/app/websocket-router.md): `app.websocket()` with `channel()`, `connect()`, `message()`, `close()` and `send()`
- [every](/docs/javascript-api/mokapi/every.md): schedule a job
- [`on('websocket')`](/docs/javascript-api/mokapi/on.md): the event handler API behind `connect()`, `message()` and `close()`
