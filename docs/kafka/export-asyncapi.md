---
title: Export an AsyncAPI Specification
description: Download the AsyncAPI specification of a mocked Kafka, MQTT or WebSocket service from the Mokapi dashboard as one JSON or YAML file in AsyncAPI 3.0.
---

# Export an AsyncAPI Specification

Mokapi can export the AsyncAPI specification of every Kafka cluster, MQTT broker and WebSocket API it
mocks. The export is one file in AsyncAPI 3.0, even if your specification uses AsyncAPI 2.x or is split
over several files. Use it to share the specification with a team, to load it into another tool, or to
check what Mokapi actually read from your files.

## Export from the Dashboard

1. Open the dashboard and select a Kafka, MQTT or WebSocket service.
2. Click **Export** at the top right of the service header.
3. Select **AsyncAPI specification**.
4. Choose **JSON** or **YAML** and click **Download**.

The file is named after the service, for example `Orders.yaml`. The export isn't available in the demo
dashboard on mokapi.io.

## Download URL

The dialog also shows the download URL, which you can copy to use in scripts or CI pipelines:

```
GET /api/services/kafka/{name}/asyncapi.json
GET /api/services/mqtt/{name}/asyncapi.yaml
GET /api/services/websocket/{name}/asyncapi.yaml
```

`{name}` is the `info.title` of the specification, URL-encoded. The response has the content type
`application/json` or `application/yaml`. The API returns `404` if the service doesn't exist.

With the dashboard on its default port 8080:

```bash
curl http://localhost:8080/api/services/kafka/Orders/asyncapi.yaml -o orders.yaml
```

## What Mokapi Exports

The export contains servers, channels, operations and the components they use. Mokapi writes the
specification as it holds it in memory, so the file can differ from your source files:

- An AsyncAPI 2.x specification is converted to AsyncAPI 3.0. Its `publish` and `subscribe` become
  entries in `operations`.
- Content from other files that you reference with `$ref` is copied into the export, either in place
  or as an entry in `components`. The file has no references to other files.
- Values that Mokapi fills in when it reads the specification are written as well, for example the
  `contentType` of a message, which defaults to `application/json`, and default values of bindings.

## Limitations

- The export is a snapshot. If the specification changes, download it again.
- The order of channels and operations can differ from your source files.

## Next Steps

- [Kafka Dashboard](/docs/kafka/dashboard.md)
- [MQTT Dashboard](/docs/mqtt/dashboard.md)
- [WebSocket Dashboard](/docs/websocket/dashboard.md)
