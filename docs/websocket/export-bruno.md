---
title: Export a Bruno Collection for a WebSocket API
description: Export a Bruno collection from the Mokapi dashboard with one WebSocket request per channel, plus example messages, query values and headers from AsyncAPI.
---

# Export a Bruno Collection for a WebSocket API

[Bruno](https://www.usebruno.com) is a free, open-source, Git-friendly API client with support for
WebSocket requests. Collections are plain files, so you can version them alongside your code.

Mokapi generates a Bruno collection from your AsyncAPI specification. Every channel becomes a WebSocket
request with the URL, query values, headers and example messages already filled in, so you can connect
and send the first message right away.

## Export from the Dashboard

1. Open the [Dashboard](/docs/websocket/dashboard.md) and select a WebSocket service.
2. Click **Export** at the top right of the service header.
3. Select **Bruno collection**.
4. Adjust the options if needed and click **Download**.

You can also copy the download URL from the dialog to use it in scripts or CI pipelines:

```
GET /api/services/websocket/{name}/bruno.yaml?baseUrl=localhost
```

Without `baseUrl`, Mokapi uses the host of the request. The API returns `404` if the service doesn't exist
and `400` if `baseUrl` is not correctly URL-encoded.

> The same menu contains **AsyncAPI specification**, which downloads the specification of the service as JSON or YAML, see [Export an AsyncAPI Specification](/docs/kafka/export-asyncapi.md).

## Import into Bruno

1. Open Bruno and choose **Open Collection** or **Import Collection**.
2. Select the downloaded file.
3. Pick the environment in the top right corner of Bruno (see [Environments](#environments)).
4. Open a request, click **Connect** and send a message.

Tested with Bruno 4.3.0.

## Options

| Option | Description |
|--------|-------------|
| **Base URL** | Host used to complete server URLs of the specification that have no hostname, for example `:8080`. Server URLs that already define a hostname are not changed. The dialog pre-fills the address you use to open the Dashboard. Change it if Mokapi runs behind a proxy or in a container. |

## What Mokapi Generates

### Requests

Every channel with an address becomes one WebSocket request. The name is the `title` of the channel. If
there is none, Mokapi uses the channel key and finally the address. Requests are sorted by channel key, not
in the order of the specification. Channels without an address are skipped.

The URL starts with `{{baseUrl}}`, followed by the address of the channel. Parameters in the address, such as
`{roomId}`, are replaced in this order:

1. The first entry of `examples` of the parameter
2. The `default` of the parameter
3. The first entry of `enum` of the parameter

If none of them is defined, the placeholder stays in the URL and you have to replace it in Bruno.

Query values and headers come from the `ws` binding of the channel. Bruno has no separate query field for
WebSocket requests, so Mokapi appends the query values to the URL. Each value is the `example` of the
schema if there is one, otherwise random data generated from the schema.

```yaml
channels:
  chat:
    address: /chats/{roomId}
    parameters:
      roomId:
        examples: [general]
    bindings:
      ws:
        query:
          type: object
          properties:
            token:
              type: string
              examples: [abc123]
```

For this channel, the exported URL is `{{baseUrl}}/chats/general?token=abc123`.

### Messages

A request offers the messages a client can send to the channel, because that is what you type into Bruno:

- the messages of the `receive` operations of the channel (Mokapi receives, the client sends)
- all messages of the channel if the specification defines no operation for it

A `receive` operation without `messages` offers all messages of its channel. With `messages: []` it
offers none.

A channel that is only used by Mokapi to send messages (`send` operations only) has no message.

Each message becomes a variant named after its `title`, then its `name`, then its key. The first variant is
selected. The payload is the first `examples` entry of the message (its `payload`), otherwise random data
generated from the payload schema.

The message type in Bruno depends on the content type of the message: `json` for `application/json` and
types ending with `+json`, `xml` for `application/xml` and types ending with `+xml`, and `text` for the
other text types. If a message has no content type, Mokapi uses `defaultContentType` of the specification.

### <a name="environments"></a>Environments

Mokapi creates one environment per server with the protocol `ws` or `wss`. Each environment defines the
variable `baseUrl`, which every request uses as prefix. The first environment is also the default of the
collection.

Hosts without a hostname, such as `:8080`, are completed with the Base URL from the export dialog. The port
is kept, also for the default server `:80` that Mokapi adds when the specification defines no WebSocket server.

| Server host in the specification | Base URL `localhost` | Resulting `baseUrl` |
|----------------------------------|----------------------|---------------------|
| `:8080` | `localhost` | `ws://localhost:8080` |
| `:80` | `localhost` | `ws://localhost:80` |
| `chat.example.com` | `localhost` | `ws://chat.example.com` |

Environments are named after the `title` of the server, then its `description`. If a server has neither,
Mokapi derives a short name from the URL. Names are lowercase with dashes, so a server titled `Local` becomes
`local`.

## Limitations

- The export is a snapshot. If the specification changes, download the collection again. Changes you made
  to exported requests are replaced when you overwrite the files.
- Messages with a binary content type, such as `application/avro` or Protobuf, are skipped, because Bruno
  sends text.
- A message with an Avro schema and a JSON content type is exported as JSON, the format Mokapi accepts for it.
- Examples of the message that are strings are used as they are, without further encoding.
- The summary of the collection is the description of the AsyncAPI `info`.
- Servers with `wss` are exported, although Mokapi itself serves only `ws`.
- Mokapi doesn't export authentication from security schemes. Add it in Bruno.
- The collection has no folders, and there is no option for the item name.

## Next Steps

- [Analyze your mocked WebSocket API in the Dashboard](/docs/websocket/dashboard.md)
- [Mock WebSocket APIs](/docs/websocket/overview.md)
