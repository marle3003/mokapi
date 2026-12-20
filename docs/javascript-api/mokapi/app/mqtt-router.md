---
title: MqttRouter
description: Handle incoming MQTT messages and publish messages to MQTT topics using the app API.
---
# MqttRouter

`MqttRouter` registers handlers for incoming MQTT messages and publishes messages to topics.
Get one via `app.mqtt()` or `app.api('My API').mqtt()`.

See [Scripting MQTT with Mokapi](/docs/mqtt/scripting.md) for task-oriented examples. The module
[`mokapi/mqtt`](/docs/javascript-api/mokapi-mqtt/publish.md) offers a `publish()` function that doesn't need the router.

```javascript
import { app } from 'mokapi'

export default function() {
    app.api('Smart Home').mqtt()
        .topic('sensors/temperature')
            .message((message) => {
                console.log(`Temperature: ${message.value}`)
            })
            .publish({ value: '21.5', retain: true })
}
```

## Methods

| Method                                              | Returns                  | Description                                       |
|-----------------------------------------------------|--------------------------|---------------------------------------------------|
| [`topic( name )`](#topic)                           | [MqttTopicRouter](#mqtttopicrouter) | Returns a router for a single topic    |
| [`message( handler, [opts] )`](#message)            | `MqttRouter`             | Registers a handler for messages on all topics    |
| [`publish( topic, message, [opts] )`](#publish)     | `MqttRouter`             | Publishes a message                               |
| [`publishAsync( topic, message, [opts] )`](#publish)| `Promise<MqttRouter>`    | Publishes a message asynchronously                |

To scope the router to one API, use [`app.api( title ).mqtt()`](/docs/javascript-api/mokapi/app/api.md).

## topic

Returns an [MqttTopicRouter](#mqtttopicrouter) for the given topic name, as defined in the
AsyncAPI specification. Publishing requires an exact topic name; wildcards (`+`, `#`) are not
allowed.

## message

Registers a handler for incoming messages on **all** topics of this router. The handler can
read and modify the message before Mokapi processes it.

| Parameter       | Type     | Description                                                                                           |
|-----------------|----------|-------------------------------------------------------------------------------------------------------|
| handler         | function | Function that receives an [MqttEventMessage](#mqtteventmessage)                                      |
| opts (optional) | object   | [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md) such as `priority`, `track`, `tags` |

```javascript
import { app } from 'mokapi'

export default function() {
    app.mqtt().message((message) => {
        console.log(`[${message.topic}] ${message.value}`)
    })
}
```

## publish

Publishes a message to the given topic. `publish()` runs synchronously, `publishAsync()`
returns a `Promise` you can `await`.

`publishAsync()` reads the message and options when you call it, so changing the message afterwards doesn't
affect what is published. Invalid arguments throw an error at the call. Client errors reject the promise,
and so does an error thrown in the `result` callback.

| Parameter       | Type   | Description                                              |
|-----------------|--------|----------------------------------------------------------|
| topic           | string | MQTT topic name                                          |
| message         | object | [MqttPublishMessage](#mqttpublishmessage)                |
| opts (optional) | object | [MqttPublishArgs](#mqttpublishargs)                      |

If the message sets neither `data` nor `value`, Mokapi generates a payload from the message
selected by `messageId`, or from any message of the topic if you set none.

```javascript
import { app } from 'mokapi'

export default function() {
    app.mqtt().publish('sensors/temperature', { value: '21.5', retain: true }, {
        result: (r) => console.log(`Published to ${r.topic}: ${r.value}`)
    })
}
```

## MqttTopicRouter

Groups handlers and publishers for a single topic. The methods behave like those of
`MqttRouter`, but `publish()` and `publishAsync()` take no topic name.

| Method                              | Returns                    | Description                                    |
|-------------------------------------|----------------------------|------------------------------------------------|
| `message( handler, [opts] )`        | `MqttTopicRouter`          | Registers a handler for messages on this topic |
| `publish( message, [opts] )`        | `MqttTopicRouter`          | Publishes a message to this topic              |
| `publishAsync( message, [opts] )`   | `Promise<MqttTopicRouter>` | Publishes a message asynchronously             |

## MqttEventMessage

| Name                  | Type           | Description                                                                                               |
|-----------------------|----------------|-----------------------------------------------------------------------------------------------------------|
| api                   | string         | Name of the MQTT API (AsyncAPI `info.title`)                                                              |
| topic                 | string         | Topic the message was published to                                                                        |
| value                 | string         | Message payload. Can be modified by the handler                                                           |
| retain                | boolean        | Whether the message is retained by the broker                                                             |
| qos                   | number         | Quality of service of the message (0, 1 or 2). Read-only, changing it has no effect                       |
| contentType           | string         | MQTT 5 content type. An empty string means not set. Setting an empty string removes it                    |
| responseTopic         | string         | MQTT 5 response topic. An empty string means not set. Setting an empty string removes it                  |
| correlationData       | string         | MQTT 5 correlation data as UTF-8 string. An empty string means not set. Setting an empty string removes it |
| messageExpiryInterval | number or null | Lifetime of the message in seconds as received, `null` if not set                                         |

The handler runs for messages from clients and for messages that scripts publish. Mokapi applies the
changes of the handler to the message before it delivers it. Bytes of `correlationData` that aren't valid
UTF-8 don't survive a round trip through JavaScript unchanged, see
[MQTT bindings](/docs/mqtt/bindings.md#correlationdata-is-a-string).

```javascript
import { app } from 'mokapi'

export default function() {
    app.mqtt().topic('home/request').message((message) => {
        console.log(`QoS ${message.qos}, reply to ${message.responseTopic}`)
        message.responseTopic = 'home/reply'
    })
}
```

## MqttPublishMessage

| Name              | Type    | Description                                                                                     |
|-------------------|---------|-------------------------------------------------------------------------------------------------|
| data (optional)   | any     | Structured data, encoded according to the topic's content type and validated against the schema |
| value (optional)  | any     | Raw value written as-is, without validation. Objects are JSON-serialized.                       |
| messageId (optional) | string | Key of the message under `channels.<channel>.messages` in the AsyncAPI specification. Selects the message used to generate or encode the payload. An unknown key throws an error such as `message 'alarm' not found in channel 'sensors/events'`. |
| retain (optional) | boolean | If `true`, the broker keeps the message and delivers it to new subscribers. Default: the `retain` of the operation binding, otherwise `false` |
| qos (optional)    | number  | Quality of service: 0, 1 or 2. Any other value throws `invalid qos: expected 0, 1 or 2`. Default: the `qos` of the operation binding, otherwise 0 |
| messageExpiryInterval (optional) | number | Lifetime of the message in seconds (MQTT 5). Default: the `messageExpiryInterval` of the operation binding |
| contentType (optional) | string | MQTT 5 content type. Default: the `contentType` of the message binding, otherwise the `contentType` of the message |
| responseTopic (optional) | string | MQTT 5 topic on which the receiver should respond. Default: the `responseTopic` of the message binding |
| correlationData (optional) | string | MQTT 5 data the receiver returns with its response, sent as UTF-8. Default: the `correlationData` of the message binding |

The options that you don't set are taken from the `mqtt` bindings of the AsyncAPI specification, see
[MQTT bindings](/docs/mqtt/bindings.md). MQTT 3.1.1 subscribers don't receive the MQTT 5 properties.

`data` is encoded and validated with the selected message (or the matching message of the
topic), also when you pass `data: null`. A `value` is never validated, so an invalid payload is
published as written. An empty `value` (`null` or `''`) publishes an empty payload. With
`retain: true`, an empty payload deletes the retained message
of the topic, as the MQTT specification defines. Connected subscribers still receive the empty
message, new subscribers get no retained message.

The examples use a topic with the message `alarm`, whose payload requires `sensorId` (string)
and `level` (`warning` or `critical`).

```javascript
import { app } from 'mokapi'

export default function() {
    // payload generated from the message 'alarm'
    app.mqtt().publish('sensors/events', { messageId: 'alarm' })

    // data validated and encoded with the message 'alarm'
    app.mqtt().publish('sensors/events', { messageId: 'alarm', data: { sensorId: 's1', level: 'critical' } })
}
```

## MqttPublishArgs

| Name              | Type     | Description                                                                                         |
|-------------------|----------|-----------------------------------------------------------------------------------------------------|
| result (optional) | function | Called with the result after the message has been published. The result contains `api`, `topic` and `value`. |
| retry (optional)  | object   | [Retry](/docs/javascript-api/mokapi/app/retry.md) settings, used when the topic is not yet available |
