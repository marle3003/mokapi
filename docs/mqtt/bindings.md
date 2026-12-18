---
title: MQTT Bindings
description: Set QoS, retain, message expiry and MQTT 5 properties such as responseTopic and correlationData in your AsyncAPI mqtt bindings and let Mokapi apply them.
---
# MQTT Bindings

The `mqtt` bindings of your AsyncAPI specification describe how a message is sent: its QoS, the retain
flag and the MQTT 5 properties. Mokapi uses the operation and message bindings as defaults for every
message that it publishes itself, for example with `mqtt.publish()` or `app.mqtt().publish()`. Server
bindings are only shown in the dashboard.

```yaml
asyncapi: 3.0.0
info:
  title: Smart Home
  version: 1.0.0
servers:
  broker:
    host: localhost:1883
    protocol: mqtt
    bindings:
      mqtt:
        clientId: dashboard
        keepAlive: 60
        maximumPacketSize: 1200
channels:
  temperature:
    address: home/temperature
    messages:
      reading:
        $ref: '#/components/messages/reading'
operations:
  publishReading:
    action: send
    channel:
      $ref: '#/channels/temperature'
    bindings:
      mqtt:
        qos: 1
        retain: true
        messageExpiryInterval: 60
components:
  messages:
    reading:
      contentType: application/json
      payload:
        type: object
        properties:
          celsius: { type: number }
      bindings:
        mqtt:
          responseTopic: home/temperature/ack
          correlationData:
            type: string
            format: uuid
```

Mokapi ignores `bindingVersion` and keys it doesn't know. They still appear in the dashboard and in the
export. You can also change bindings without editing the specification, see
[Patching](/docs/configuration/patching.md).

## Server bindings

Set server bindings under `servers.<name>.bindings.mqtt`. Mokapi reads and validates them, shows them in
the [dashboard](/docs/mqtt/dashboard.md#overview-of-your-mocked-mqtt-cluster) and writes them on export.
They don't change how the broker behaves.

| Key                     | Type    | Description                                                              |
|-------------------------|---------|--------------------------------------------------------------------------|
| `clientId`              | string  | Client id of the client that connects to this server                     |
| `cleanSession`          | boolean | Whether the client starts with a clean session                           |
| `lastWill`              | object  | `topic`, `qos` (0 to 2), `message` and `retain` of the last will         |
| `keepAlive`             | integer | Keep alive interval of the client in seconds                             |
| `sessionExpiryInterval` | integer | Session expiry interval in seconds (MQTT 5)                              |
| `maximumPacketSize`     | integer | Maximum packet size in bytes (MQTT 5)                                    |

## Operation bindings

Set operation bindings under `operations.<name>.bindings.mqtt`. Mokapi uses them as defaults for a message
that a script publishes.

| Key                     | Type    | Description                                                                                      |
|-------------------------|---------|--------------------------------------------------------------------------------------------------|
| `qos`                   | integer | Quality of service, 0, 1 or 2. Default: 0                                                        |
| `retain`                | boolean | Whether the broker keeps the message for new subscribers. Default: `false`                       |
| `messageExpiryInterval` | integer | Lifetime of the message in seconds (MQTT 5). Default: the message doesn't expire                 |

If you write a schema instead of an integer for `messageExpiryInterval`, Mokapi keeps and displays it,
but doesn't use it as a default.

## Message bindings

Set message bindings under `components.messages.<name>.bindings.mqtt` or inline in the channel's message.
Mokapi uses them as defaults for a message that a script publishes.

| Key                      | Type             | Description                                                                                       |
|--------------------------|------------------|---------------------------------------------------------------------------------------------------|
| `contentType`            | string           | MIME type of the payload. Default: the `contentType` of the message                               |
| `payloadFormatIndicator` | integer          | `0` for unspecified bytes, `1` for UTF-8 text. Mokapi only sends it, it doesn't check the payload |
| `responseTopic`          | string or schema | Topic on which the receiver should send its response                                              |
| `correlationData`        | schema           | Data the receiver returns with its response to match it to the request                            |

If `responseTopic` or `correlationData` is a schema, Mokapi generates a value from it for each message. With
`type: string` and `format: uuid`, every message gets a new UUID. A plain string for `responseTopic` is
used as it is.

## Precedence

For each value, Mokapi takes the first one that is set:

1. the argument of the script, for example `qos: 0` in `mqtt.publish()`
2. the operation or message binding
3. the built-in default: QoS 0, no retain flag, no properties

A script can therefore turn off a binding. `retain: false` overrides `retain: true` from the operation.
A script argument that is `undefined` or `null` counts as not set.

```javascript
import mqtt from 'mokapi/mqtt'

export default function() {
    // QoS 1, retained, expires after 60 seconds, contentType, responseTopic
    // and correlationData come from the bindings
    mqtt.publish({ topic: 'home/temperature' })

    // the arguments override the bindings
    mqtt.publish({
        topic: 'home/temperature',
        qos: 0,
        retain: false,
        messageExpiryInterval: 10,
        correlationData: 'request-1'
    })
}
```

A `qos` other than 0, 1 or 2 throws `invalid qos: expected 0, 1 or 2`. For
all options, see [MqttPublishMessage](/docs/javascript-api/mokapi/app/mqtt-router.md#mqttpublishmessage).

## Which operation applies

Mokapi looks for the operations that reference the channel of the topic and include the message that it
publishes. An operation without `messages` includes all messages of its channel. If several operations
match, the first `send` operation wins, then the first `receive` operation. Within the same action, the
operation that comes first in the specification wins. With several files, Mokapi takes the order of the
files first and the order within a file second.

Mokapi knows the message if you set `messageId`, or if it picked the message to generate or validate the
payload. If you publish a raw `value` without `messageId`, Mokapi doesn't guess:

| Channel                  | Result                                                                       |
|--------------------------|------------------------------------------------------------------------------|
| exactly one message      | Mokapi uses this message, operation and message bindings apply               |
| more than one message    | Only the operation bindings apply, the message bindings are left out         |

## Message expiry

`messageExpiryInterval` limits how long a message stays valid, in seconds. Mokapi counts from the moment it
received the message. The interval applies to retained messages and to QoS 1 and 2 messages that wait for an
offline session. Mokapi checks it when it delivers the message. An expired message isn't delivered, and an
expired retained message is removed from its topic.

When Mokapi delivers the message, it sends the remaining interval, which is the interval minus the whole
seconds the message was held. A retained message with an interval of 60 that a client subscribes to after 20
seconds arrives with an interval of 40.

## MQTT 3.1.1 and MQTT 5

Properties exist only in MQTT 5. Mokapi stores them with the message and sends them to MQTT 5
subscribers. An MQTT 3.1.1 subscriber receives the same message without properties. QoS and retain apply to
both versions.

## Messages from clients

The bindings apply only to the messages that Mokapi produces. If a client publishes a message, Mokapi uses
its QoS and retain flag as sent, even if they differ from the operation binding. Mokapi doesn't validate
them against the bindings.

Mokapi forwards the MQTT 5 properties that the client sends (`contentType`, `payloadFormatIndicator`,
`responseTopic`, `correlationData` and `messageExpiryInterval`) unchanged to MQTT 5 subscribers. This
includes retained messages and redelivery after a reconnect. An `on('mqtt')` handler can read and change
them, see [MqttEventMessage](/docs/javascript-api/mokapi/app/mqtt-router.md#mqtteventmessage).

## correlationData is a string

`correlationData` is binary in MQTT, but a script reads and writes it as a UTF-8 string. This fits the
usual case, where a client sends a UUID or some text. Bytes that aren't valid UTF-8 don't survive a round
trip through JavaScript unchanged.

## Invalid values

Mokapi checks the typed keys when it loads the specification. A value of the wrong type or outside its range
fails the load, and Mokapi logs the error. This happens, for example, with `qos: 3`, a
`payloadFormatIndicator` other than 0 or 1, or a negative `messageExpiryInterval`.

## Example: request and response

This example publishes a temperature reading with the bindings from the specification above. A handler
answers a request on the response topic and returns the correlation data.

```javascript
import { on } from 'mokapi'
import mqtt from 'mokapi/mqtt'

export default function() {
    // QoS 1, retained, expires after 60 seconds, with responseTopic and a generated correlationData
    mqtt.publish({ topic: 'home/temperature' })

    on('mqtt', (msg) => {
        // request and response: read the properties of the request, answer on the response topic
        if (msg.responseTopic) {
            mqtt.publish({
                topic: msg.responseTopic,
                value: 'ok',
                correlationData: msg.correlationData
            })
        }
    })
}
```

An MQTT 5 subscriber on `home/temperature` receives the reading with QoS 1, the retain flag, the content
type `application/json`, the response topic `home/temperature/ack`, a UUID as correlation data and a message
expiry interval of 60 seconds. In the dashboard, the message log shows the QoS and the properties, see
[Message details](/docs/mqtt/dashboard.md#message-details).

## Dashboard and export

The dashboard shows the server bindings in the server view, the operations of a topic with their bindings
in the topic's **Config** tab and the bindings of each message in its **Bindings** tab, see
[Dashboard](/docs/mqtt/dashboard.md). The AsyncAPI export contains all `mqtt` bindings.
