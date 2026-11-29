---
title: "WebSocket API Mocking: Build a Chat Room Mock with Mokapi"
description: Learn how to set up Mokapi to mock a WebSocket chat server using an AsyncAPI specification, including message validation, scripted replies, and dashboard monitoring.
---

# Mocking a Chat Room with AsyncAPI WebSocket

## Overview

This guide walks through a complete real-time chat workflow using Mokapi as a mock WebSocket server.
By the end, you'll have:

1. Defined a WebSocket server and a `/chat/{roomId}` channel using AsyncAPI.
2. Started Mokapi to simulate the server and validate messages against the schema.
3. Connected two clients to the same chat room.
4. Used a Mokapi Script to broadcast messages to all clients in the room.
5. Seen what happens when a message doesn't match the schema.

## Define the AsyncAPI Specification

Create an AsyncAPI file (`asyncapi.yaml`) describing the WebSocket server and the chat channel.

```yaml
asyncapi: 3.0.0
info:
  title: Chat Service
  version: 1.0.0
  description: This AsyncAPI document defines the WebSocket server for a simple chat application.

servers:
  mokapi:
    host: 'localhost:8765'
    protocol: ws
    description: Mock WebSocket server provided by Mokapi.

channels:
  chat:
    address: /chat/{roomId}
    description: A chat room. Each roomId is a separate, isolated room.
    parameters:
      roomId:
        description: Unique identifier for the chat room.
    messages:
      ChatMessage:
        $ref: '#/components/messages/ChatMessage'

operations:
  sendChatMessage:
    action: send
    summary: Client sends a chat message to the room.
    channel:
      $ref: '#/channels/chat'
    messages:
      - $ref: '#/channels/chat/messages/ChatMessage'

  receiveChatMessage:
    action: receive
    summary: Server broadcasts a chat message to all clients in the room.
    channel:
      $ref: '#/channels/chat'
    messages:
      - $ref: '#/channels/chat/messages/ChatMessage'

components:
  messages:
    ChatMessage:
      name: ChatMessage
      title: A chat message
      contentType: application/json
      payload:
        type: object
        properties:
          userId:
            type: string
            description: The ID of the user sending the message.
          text:
            type: string
            description: The message content.
        required:
          - userId
          - text
```

The `required` field ensures every message includes a `userId` and `text`. Mokapi enforces this
automatically once the server is running.

The `{roomId}` parameter in the channel address means `/chat/room-1` and `/chat/room-2` are
separate rooms — clients in different rooms are isolated from each other.

## Start Mokapi

Start Mokapi with the AsyncAPI file to simulate the WebSocket server:

```bash
mokapi asyncapi.yaml
```

Mokapi's log output will confirm a WebSocket server is running at `localhost:8765`, ready to accept
connections.

``` box=warning title="Avoid port 8080 for WebSocket servers"
Mokapi uses port `8080` by default for its dashboard, health checks, and MCP server. If your
AsyncAPI spec sets the WebSocket host to `localhost:8080`, it will conflict with these built-in
services. Use a different port in your spec — this guide uses `8765` — or move Mokapi's built-in
services away from `8080` using all three flags:

```bash
mokapi --api-port 9000 --health-port 9000 --mcp-server-port 9001 asyncapi.yaml
```

See the [CLI flags reference](/docs/configuration/static/cli-flags) for all available options.
```

## Add a Broadcast Script

By default, Mokapi validates incoming messages but doesn't send anything back. To simulate a chat
server that broadcasts each message to everyone in the room, add a Mokapi Script.

Create a file called `chat.js`:

```javascript
import { on } from 'mokapi'

export default function() {
  on('websocket', function(event) {
    if (event.type === 'message') {
      // Broadcast the message to all clients in the same room
      event.broadcast({
        userId: event.message.userId,
        text: event.message.text
      })
    }
  })
}
```

Start Mokapi with both files:

```bash
mokapi asyncapi.yaml chat.js
```

Now every message a client sends is broadcast to all other clients connected to the same room.

## Connect Two Clients

Use any standard WebSocket client to connect two clients to the same room. Here's an example using
the `ws` library for Node.js:

```javascript
import WebSocket from 'ws'

// Connect Alice and Bob to the same room
const alice = new WebSocket('ws://localhost:8765/chat/room-1')
const bob   = new WebSocket('ws://localhost:8765/chat/room-2') // different room — won't receive Alice's messages
const carol = new WebSocket('ws://localhost:8765/chat/room-1') // same room as Alice

carol.on('message', (data) => {
  console.log('Carol received:', data.toString())
  // prints: {"userId":"alice","text":"Hello everyone!"}
})

alice.on('open', () => {
  alice.send(JSON.stringify({
    userId: 'alice',
    text: 'Hello everyone!'
  }))
})
```

Mokapi receives Alice's message, validates it against the `ChatMessage` schema, and broadcasts it to
all clients in `room-1` — Alice and Carol. Bob, who is in `room-2`, receives nothing.

## Monitor Messages in the Dashboard

Instead of writing a subscriber just to check that messages are flowing, you can use Mokapi's web
dashboard to inspect WebSocket traffic directly.

1. Open the dashboard, by default at http://localhost:8080.
2. Click **WebSocket** in the sidebar and select `Chat Service`.
3. Open the **Messages** sub tab. The log lists the messages with path, source, destination,
   value and time, newest first.
4. Click a message to see its details next to the table: the value, the client, the content type
   and, for an invalid message, the validation errors.

The log shows the full conversation:

| Source       | Destination        | Value                                         | Time     |
|--------------|--------------------|-----------------------------------------------|----------|
| 127.0.0.1    | server             | `{"userId":"alice","text":"Hello everyone!"}` | 10:42:01 |
| server       | 127.0.0.1          | `{"userId":"alice","text":"Hello everyone!"}` | 10:42:01 |
| server       | 127.0.0.3          | `{"userId":"alice","text":"Hello everyone!"}` | 10:42:01 |

The first row has the direction `send` (client to server), the other two `receive` (server to
client). See [Analyze your mocked WebSocket API in Dashboard](/docs/websocket/dashboard.md) for
filters, the connection request log and the other features of the dashboard.

## Schema Validation

Every message sent by a client is validated against the `ChatMessage` schema defined in
`asyncapi.yaml`. If a message doesn't conform to the schema:

- Mokapi closes the connection with a WebSocket status code and a reason describing the violation.
- Mokapi logs a validation error.
- The dashboard shows the invalid message, marked red, with its validation errors.

## Test an Invalid Message

Send a message that's missing the required `userId` field:

```javascript
alice.send(JSON.stringify({ text: 'oops, forgot my userId' }))
```

Mokapi rejects this message because `userId` is required by the schema. The connection is closed
with status `1003 Unsupported Data` and a reason like:

```
Validation error: #/required: required properties are missing: userId
```

## Send a Welcome Message on Connect

Use the `connect` event to send a message to a client as soon as they connect, before they send
anything:

```javascript
import { on } from 'mokapi'

export default function() {
  on('websocket', function(event) {
    if (event.type === 'connect') {
      event.client.send({ userId: 'server', text: 'welcome to the chat!' })
      event.broadcast({ userId: 'server', text: `${event.client.query['userId']} joined` })
    }
    if (event.type === 'message') {
      event.broadcast({
        userId: event.message.userId,
        text: event.message.text
      })
    }
    if (event.type === 'close') {
      event.broadcast({ userId: 'server', text: `${event.client.query['userId']} left` })
    }
  })
}
```

This models a complete chat room lifecycle — join notification, message broadcasting, and leave
notification — all in one handler.

## Reply to a Specific Client

To send a response only to the client that sent the message rather than broadcasting to everyone,
use `event.reply` in your script:

```javascript
import { on } from 'mokapi'

export default function() {
  on('websocket', function(event) {
    if (event.type === 'message') {
      if (event.message.text === 'ping') {
        event.reply({ userId: 'server', text: 'pong' })
        return
      }
      event.broadcast({
        userId: event.message.userId,
        text: event.message.text
      })
    }
  })
}
```

## Next Steps

- [WebSocket Overview](/docs/websocket/overview.md): Learn more about how Mokapi simulates WebSocket servers.
- [Scripting WebSocket with Mokapi](/docs/websocket/scripting.md): Welcome, reply, broadcast and push messages with a script.
- [JavaScript API](/docs/javascript-api/overview.md): Add dynamic behavior, simulate errors, or build stateful mock logic with Mokapi Scripts.