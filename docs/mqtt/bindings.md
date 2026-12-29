---
title: MQTT Bindings
description: Set QoS, retain, last will and maximum packet size in your AsyncAPI mqtt bindings. Mokapi applies them and rejects client messages that break them.
---
# MQTT Bindings

The `mqtt` bindings of your AsyncAPI specification describe how a message is sent: its QoS, the retain
flag and the MQTT 5 properties. Mokapi uses the operation and message bindings as defaults for every
message that it publishes itself, for example with `mqtt.publish()` or `app.mqtt().publish()`. It also
checks the messages and connections of clients against them and rejects what breaks them, see
[Checks on client messages](#checks-on-client-messages).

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
`lastWill` and `maximumPacketSize` also apply to clients that connect, the other keys are informational.

| Key                     | Type    | Description                                                                          |
|-------------------------|---------|--------------------------------------------------------------------------------------|
| `clientId`              | string  | Client id of the client that connects to this server. Not checked                    |
| `cleanSession`          | boolean | Whether the client starts with a clean session. Not checked                          |
| `lastWill`              | object  | `topic`, `qos` (0 to 2), `message` and `retain` of the last will. Checked on CONNECT |
| `keepAlive`             | integer | Keep alive interval of the client in seconds. Not checked                            |
| `sessionExpiryInterval` | integer | Session expiry interval in seconds (MQTT 5). Not checked                             |
| `maximumPacketSize`     | integer | Maximum packet size in bytes (MQTT 5). Announced in CONNACK and enforced             |

## Operation bindings

Set operation bindings under `operations.<name>.bindings.mqtt`. Mokapi uses them as defaults for a message
that a script publishes, and `qos` and `retain` limit what a client may publish.

| Key                     | Type    | Description                                                                                      |
|-------------------------|---------|--------------------------------------------------------------------------------------------------|
| `qos`                   | integer | Quality of service, 0, 1 or 2. Default for scripts: 0. For clients it is the maximum             |
| `retain`                | boolean | Whether the broker keeps the message for new subscribers. Default for scripts: `false`. With `false`, clients can't publish with the retain flag |
| `messageExpiryInterval` | integer | Lifetime of the message in seconds (MQTT 5). Default: the message doesn't expire                 |

If you write a schema instead of an integer for `messageExpiryInterval`, Mokapi keeps and displays it,
but doesn't use it as a default.

## Message bindings

Set message bindings under `components.messages.<name>.bindings.mqtt` or inline in the channel's message.
Mokapi uses them as defaults for a message that a script publishes.

| Key                      | Type             | Description                                                                                       |
|--------------------------|------------------|---------------------------------------------------------------------------------------------------|
| `contentType`            | string           | MIME type of the payload. Default: the `contentType` of the message                               |
| `payloadFormatIndicator` | integer          | `0` for unspecified bytes, `1` for UTF-8 text. With `1`, Mokapi rejects a client payload that isn't valid UTF-8 |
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
publishes. An operation without `messages` includes all messages of its channel, while `messages: []`
includes none. If several operations match, the first `send` operation wins, then the first `receive`
operation. Within the same action, the operation that comes first in the specification wins. With
several files, Mokapi takes the order of the files first and the order within a file second.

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

## Delivery to subscribers

Mokapi completes the QoS handshake in both directions. A client that publishes with QoS 2 gets a PUBREC and,
after its PUBREL, a PUBCOMP. Mokapi handles the message when the first PUBLISH arrives, so a PUBLISH that the
client repeats with the same packet identifier before the PUBREL doesn't deliver the message a second time.
A subscriber with QoS 2 answers the PUBLISH of Mokapi with a PUBREC, and Mokapi sends the PUBREL and waits
for the PUBCOMP.

Mokapi sends a delivery with QoS 1 or 2 again with the DUP flag as long as the subscriber hasn't acknowledged
it. A QoS 1 delivery ends with the PUBACK, a QoS 2 delivery with the PUBCOMP. For an MQTT 3.1.1 subscriber,
Mokapi resends every 10 seconds, and the interval isn't configurable. For an MQTT 5 subscriber, Mokapi
resends only when the session resumes after a reconnect with a persistent session, because MQTT 5 doesn't
allow a resend on an open connection. Messages with an expired `messageExpiryInterval` are dropped instead of
resent.

## MQTT 3.1.1 and MQTT 5

Properties exist only in MQTT 5. Mokapi stores them with the message and sends them to MQTT 5
subscribers. An MQTT 3.1.1 subscriber receives the same message without properties. QoS and retain apply to
both versions.

## Checks on client messages

Mokapi checks every PUBLISH and every CONNECT of a client against the bindings and rejects what
breaks them. A rejected message isn't retained, isn't delivered to subscribers and doesn't run
`on('mqtt')` handlers. The [message log](/docs/mqtt/dashboard.md#rejected-messages) lists it with the
reason.

### PUBLISH

Mokapi checks these points in this order and rejects the message at the first one that fails:

| Check                    | Rejected when                                                                             | Reason code |
|--------------------------|-------------------------------------------------------------------------------------------|-------------|
| Payload schema           | the payload doesn't match the schema of the message                                       | 153 (0x99)  |
| QoS                      | the QoS of the PUBLISH is higher than `qos` of the operation, which is a maximum          | 131 (0x83)  |
| Retain                   | the retain flag is set and the operation has `retain: false`                              | 131 (0x83)  |
| `payloadFormatIndicator` | the payload isn't valid UTF-8 and the message binding or the client's MQTT 5 property is `1` | 153 (0x99)  |

With `qos: 1`, a client can publish with QoS 0 and 1 but not with QoS 2. `retain: true` allows the retain
flag but doesn't require it. The client property `payloadFormatIndicator` counts as well, so a client
that announces UTF-8 text must send it.

An MQTT 5 client gets the reason code with a reason string in the PUBACK (QoS 1) or in the PUBREC (QoS 2):

```
qos 2 exceeds binding qos 1 of operation publishReading
retain is not allowed by binding of operation publishReading
payload is not valid UTF-8 (payloadFormatIndicator 1 of message reading)
```

A schema error carries the validation message, for example
`Validation error count 1: #/celsius/type: invalid type, expected number but got string`.

### Last will

If the server binding has `lastWill`, Mokapi checks the will of every client that connects to this
server. The will is checked only when `lastWill` is set. Mokapi rejects the CONNECT when:

| Check             | Rejected when                                                              | Reason code |
|-------------------|----------------------------------------------------------------------------|-------------|
| Missing will      | the client sends no will                                                   | 131 (0x83)  |
| Topic             | the will topic differs from `lastWill.topic`, or the topic doesn't exist   | 144 (0x90)  |
| QoS               | the will QoS is higher than `lastWill.qos`                                 | 131 (0x83)  |
| Retain            | the will has the retain flag and `lastWill.retain` is `false`              | 131 (0x83)  |
| Payload           | the will payload doesn't match the schema of the will topic                | 153 (0x99)  |

Mokapi checks all of this before it creates the session, so a rejected CONNECT leaves no session behind.
After the CONNACK with the reason code, Mokapi closes the connection, as MQTT 5 requires.
The error texts look like this:

```
last will is required by binding of server broker
will topic 'home/other' does not match lastWill topic 'home/status' of server broker
will qos 2 exceeds lastWill qos 1 of server broker
will retain is not allowed by lastWill of server broker
```

Without `lastWill` in the binding, Mokapi doesn't check the will, except that a will topic must exist
in the specification.

Mokapi checks the will again when it publishes it, because the specification can change in between.
A will whose topic or payload no longer matches is not delivered, and Mokapi logs an error. See
[Last will](/docs/mqtt/overview.md#last-will) for when Mokapi publishes the will.

### Maximum packet size

`maximumPacketSize` in the server binding limits the size of a packet that a client may send. Mokapi
announces the limit to MQTT 5 clients in the CONNACK (Maximum Packet Size property) and checks the size
of every packet before it reads the body. A larger packet ends the connection. An MQTT 5 client gets a
DISCONNECT with the reason code 149 (0x95, Packet too large), an MQTT 3.1.1 client sees the connection
close. The request log shows a `DISCONNECT` with reason 149 and the text
`packet size 2048 exceeds maximumPacketSize 1200 of server broker`. The limit also applies to the
CONNECT itself. Mokapi closes the connection without a DISCONNECT then, because the client doesn't
know the limit yet.

### MQTT 5 and MQTT 3.1.1

An MQTT 5 client learns the reason from the PUBACK, PUBREC or CONNACK reason code and its reason string.
MQTT 3.1.1 has no reason codes for these cases, so the behavior differs:

- A rejected PUBLISH with QoS 0 gets no answer in either version.
- A rejected PUBLISH with QoS 1 gets no PUBACK in MQTT 3.1.1, and a rejected PUBLISH with QoS 2 gets no
  PUBREC. The 3.1.1 acknowledgements have no reason byte, so Mokapi can't tell the client. Accepted
  messages are still acknowledged.
- A rejected CONNECT of an MQTT 3.1.1 client is closed without a CONNACK. The request log still shows
  the reason code that an MQTT 5 client would have got, and the error.

### What isn't checked

- Keys that aren't set. Without `qos` in the operation binding, any QoS is accepted. The same applies to
  `retain`, `payloadFormatIndicator` and `lastWill`.
- Messages that a script publishes with `mqtt.publish()` or `app.mqtt().publish()`.
- A change that an `on('mqtt')` handler makes to a message. Mokapi checks the schema again after the handlers
  ran, but not QoS, retain or `payloadFormatIndicator`. A schema error at this point is rejected like
  any other, with reason code 153.
- Topics without a channel, such as `$SYS/...`.

### Which message and operation Mokapi checks

Mokapi picks the message by the payload: it takes the first message of the channel whose payload schema
matches. It tries the messages of `send` operations before those of `receive` operations. Within the same
action, the operation and then the message that comes first in the specification wins. Operations with
`messages: []` contribute no message. If every operation of the channel has `messages: []`, Mokapi
uses the messages of the channel instead. A message without a payload schema matches every payload. The
operation of the chosen message supplies `qos` and `retain`, as described in
[Which operation applies](#which-operation-applies). This also applies to
`data` in `publish()` and `produce()` of scripts, so the same payload always selects the same message.

### Which server applies

Mokapi finds the server binding by the port the client connected to and compares it with the port of
`host` in `servers`. A host without a port counts as 1883. If no server matches and the specification has
exactly one MQTT server, Mokapi uses that one, so a Docker port mapping such as `-p 11883:1883` still
works. With several MQTT servers and no match, Mokapi doesn't check the server bindings.

```yaml
servers:
  broker:
    host: localhost:1883
    protocol: mqtt
    bindings:
      mqtt:
        lastWill:
          topic: home/status
          qos: 1
          retain: true
        maximumPacketSize: 1200
  open:
    host: localhost:1884
    protocol: mqtt
```

Clients on port 1883 must send the will and stay within 1200 bytes per packet. Clients on port 1884
have no checks.

### MQTT 5 properties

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

An MQTT 5 subscriber on `home/temperature` receives the reading with QoS 1, the content type
`application/json`, the response topic `home/temperature/ack`, a UUID as correlation data and a message
expiry interval of 60 seconds. A client that subscribes later gets the retained reading with the retain flag
and the rest of the 60 seconds. In the dashboard, the message log shows the QoS and the properties, see
[Message details](/docs/mqtt/dashboard.md#message-details).

## Dashboard and export

The dashboard shows the server bindings in the server view, the operations of a topic with their bindings
in the topic's **Config** tab and the bindings of each message in its **Bindings** tab, see
[Dashboard](/docs/mqtt/dashboard.md). The AsyncAPI export contains all `mqtt` bindings.
