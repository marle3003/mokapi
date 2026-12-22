---
title: Scripting MQTT with Mokapi
description: Use Mokapi Scripts to publish MQTT messages on an HTTP request or a schedule, react to incoming messages, keep a retained status and test your clients.
---
# Scripting MQTT with Mokapi

A Mokapi Script controls what your mocked MQTT broker does beyond what the AsyncAPI specification
describes. It can publish messages when something happens, change or answer the messages that clients
send, keep a retained status and publish messages that break the schema.

## Setup

The examples on this page share one AsyncAPI specification, one OpenAPI specification and one script.
The AsyncAPI specification defines seven topics, and each task below uses its own topics.

```yaml tab=asyncapi.yml
asyncapi: 3.0.0
info:
  title: Sensor Service
  version: 1.0.0
servers:
  broker:
    host: localhost:1883
    protocol: mqtt
defaultContentType: application/json
channels:
  motion:
    address: sensors/motion
    messages:
      motion: { $ref: '#/components/messages/motion' }
  humidity:
    address: sensors/humidity
    messages:
      humidity: { $ref: '#/components/messages/humidity' }
  pressure:
    address: sensors/pressure
    messages:
      reading: { $ref: '#/components/messages/reading' }
  temperature:
    address: sensors/temperature
    messages:
      reading: { $ref: '#/components/messages/reading' }
  alerts:
    address: sensors/alerts
    messages:
      alert: { $ref: '#/components/messages/alert' }
  status:
    address: devices/status
    messages:
      status: { $ref: '#/components/messages/status' }
  battery:
    address: sensors/battery
    messages:
      battery: { $ref: '#/components/messages/battery' }
operations:
  receiveMotion:
    action: receive
    channel: { $ref: '#/channels/motion' }
  receiveHumidity:
    action: receive
    channel: { $ref: '#/channels/humidity' }
  receivePressure:
    action: receive
    channel: { $ref: '#/channels/pressure' }
  receiveTemperature:
    action: receive
    channel: { $ref: '#/channels/temperature' }
  sendAlerts:
    action: send
    channel: { $ref: '#/channels/alerts' }
  sendStatus:
    action: send
    channel: { $ref: '#/channels/status' }
  receiveBattery:
    action: receive
    channel: { $ref: '#/channels/battery' }
components:
  messages:
    motion:
      payload:
        type: object
        required: [sensorId, detected]
        properties:
          sensorId: { type: string }
          detected: { type: boolean }
    humidity:
      payload:
        type: object
        required: [sensorId, value, unit]
        properties:
          sensorId: { type: string }
          value: { type: number, minimum: 0, maximum: 100 }
          unit: { type: string, enum: ['%'] }
    reading:
      payload:
        type: object
        required: [sensorId, value]
        properties:
          sensorId: { type: string }
          value: { type: number }
          unit: { type: string }
    alert:
      payload:
        type: object
        required: [sensorId, value, text]
        properties:
          sensorId: { type: string }
          value: { type: number }
          text: { type: string }
    status:
      payload:
        type: object
        required: [state]
        properties:
          state: { type: string, enum: [online, offline] }
    battery:
      payload:
        type: object
        required: [sensorId, level]
        properties:
          sensorId: { type: string }
          level: { type: integer, minimum: 0, maximum: 100 }
```

```yaml tab=openapi.yml
openapi: 3.0.0
info:
  title: Sensor Gateway
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /motion:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [sensorId, detected]
              properties:
                sensorId: { type: string }
                detected: { type: boolean }
      responses:
        '204':
          description: Motion published to MQTT
  /devices/status:
    delete:
      description: Removes the retained status
      responses:
        '204':
          description: Retained status removed
  /sensors/battery/invalid:
    post:
      description: Publishes a battery reading that doesn't match the schema, on purpose
      responses:
        '204':
          description: Reading published without validation
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, every } from 'mokapi'` at the top and move the code of every task into the one
`export default function()` that the script exports. Start Mokapi with both specifications and the script:

```bash
mokapi asyncapi.yml openapi.yml script.js
```

Mokapi starts the MQTT broker on `localhost:1883` and the HTTP server on `localhost:3000`.

## Publish a message on an HTTP request

An HTTP endpoint of your script publishes a message to a topic. This is useful when your application under
test reacts to events that another system would normally send. `app.http()` matches the path against the
OpenAPI specification, so `POST /motion` must exist there.

```javascript
import { app } from 'mokapi'

export default function() {
    // An HTTP request publishes an MQTT message
    app.http().post('/motion', (req, res) => {
        app.mqtt().publish('sensors/motion', { data: req.body })
        res.statusCode = 204
    })
}
```

Subscribe to the topic in one terminal and send a request from another:

```bash
mosquitto_sub -h localhost -p 1883 -t sensors/motion -v
```

```bash
curl -X POST http://localhost:3000/motion -H 'Content-Type: application/json' -d '{"sensorId": "m1", "detected": true}'
```

The request returns `204 No Content`, and the subscriber prints the message:

```
sensors/motion {"sensorId":"m1","detected":true}
```

## Publish messages periodically

A job publishes a message on a schedule, for example to simulate a sensor. `every()` runs immediately and
then once per interval. Without `data` or `value`, Mokapi generates a message that matches the schema.

```javascript
import { app, every } from 'mokapi'

export default function() {
    // A job publishes a generated reading every 10 seconds
    every('10s', () => {
        app.mqtt().publish('sensors/humidity', {})
    })
}
```

Subscribe to the topic:

```bash
mosquitto_sub -h localhost -p 1883 -t sensors/humidity -v
```

The topic `sensors/humidity` receives a new message every 10 seconds. The values differ each time:

```
sensors/humidity {"sensorId":"3f5c6b16-ab4d-43c0-87e6-42c418646961","value":82.88964364278658,"unit":"%"}
sensors/humidity {"sensorId":"a3be6173-b7d4-4480-bd7f-3a163aad8455","value":12.742070074917876,"unit":"%"}
```

## Change incoming messages

A `message()` handler runs for every message that a client publishes to the topic, before Mokapi delivers it
to the subscribers. The handler can change the value. In this example, it rounds the pressure to one decimal
place and adds the unit.

`message.value` is a string, so the handler parses and stringifies JSON.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler changes messages before they are delivered
    app.mqtt().topic('sensors/pressure').message((message) => {
        const reading = JSON.parse(message.value)
        reading.value = Math.round(reading.value * 10) / 10
        reading.unit = 'hPa'
        message.value = JSON.stringify(reading)
    })
}
```

Subscribe in one terminal and publish a reading from another:

```bash
mosquitto_sub -h localhost -p 1883 -t sensors/pressure -v
```

```bash
mosquitto_pub -h localhost -p 1883 -t sensors/pressure -m '{"sensorId": "p1", "value": 1013.2567}'
```

The subscriber gets the changed message:

```
sensors/pressure {"sensorId":"p1","value":1013.3,"unit":"hPa"}
```

Mokapi validates the message again after the handler ran. If the handler changes the value so that it no
longer matches the schema, the publisher with QoS 1 or 2 gets the reason code `153` (Payload format invalid) in the
PUBACK (QoS 1) or PUBREC (QoS 2), as in [Publish invalid messages](#publish-invalid-messages).

## React on another topic

A handler on one topic publishes a message to another topic. This simulates a service that watches a sensor
and raises an alert, here when the temperature is over 30.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler publishes an alert on another topic. topic('sensors/temperature') limits it
    // to this topic, app.mqtt().message() would also run for the alert itself
    app.mqtt().topic('sensors/temperature').message((message) => {
        const reading = JSON.parse(message.value)
        if (reading.value > 30) {
            const alert = { sensorId: reading.sensorId, value: reading.value, text: 'Too hot' }
            console.log(`Alert: ${JSON.stringify(alert)}`)
            app.mqtt().publish('sensors/alerts', { data: alert })
        }
    })
}
```

`topic('sensors/temperature')` limits the handler to this topic. The handler also logs the alert with
`console.log()`, so you can find it in the dashboard (see below).

```` box=info title="Publish on the same topic"
A handler that is registered with `app.mqtt().message()` and no `topic()` runs for every message, including
the ones that the script publishes itself. If it publishes, it needs a guard. Without one, it triggers itself
again and never stops.

```javascript
app.mqtt().message((message) => {
    if (message.topic === 'sensors/alerts') return
    app.mqtt().publish('sensors/alerts', { data: { sensorId: 's1', value: 0, text: 'Seen' } })
})
```
````

Subscribe to the alerts and publish two readings:

```bash
mosquitto_sub -h localhost -p 1883 -t sensors/alerts -v
```

```bash
mosquitto_pub -h localhost -p 1883 -t sensors/temperature -m '{"sensorId": "t1", "value": 20}'
mosquitto_pub -h localhost -p 1883 -t sensors/temperature -m '{"sensorId": "t1", "value": 35}'
```

The reading of 20 triggers nothing. The reading of 35 triggers one alert:

```
sensors/alerts {"sensorId":"t1","value":35,"text":"Too hot"}
```

The handler runs before Mokapi delivers the original reading, so the alert reaches its subscribers first.

## Retained messages

A retained message is stored by the broker and delivered to every new subscriber at once. Your script can
publish one at startup, so a client that connects later still learns the last state of a device. A message with
an empty `value` and `retain: true` removes the retained message.

```javascript
import { app } from 'mokapi'

export default function() {
    // New subscribers get the retained status. An empty retained value removes it
    app.mqtt().publish('devices/status', { data: { state: 'online' }, retain: true })
    app.http().delete('/devices/status', (req, res) => {
        app.mqtt().publish('devices/status', { value: '', retain: true })
        res.statusCode = 204
    })
}
```

A new subscriber receives the status right after it subscribes, no new publish needed:

```bash
mosquitto_sub -h localhost -p 1883 -t devices/status -v
```

```
devices/status {"state":"online"}
```

Remove the retained message:

```bash
curl -X DELETE http://localhost:3000/devices/status
```

Subscribers that are still connected receive the empty message, which `mosquitto_sub -v` prints as
`devices/status (null)`. A subscriber that connects afterwards gets nothing.

## QoS and MQTT 5 properties

`publish()` takes `qos`, `messageExpiryInterval`, `contentType`, `responseTopic` and `correlationData`
besides `retain`. What you don't set comes from the `mqtt` bindings of the AsyncAPI specification, and
without a binding Mokapi uses QoS 0 and no properties. See [MQTT bindings](/docs/mqtt/bindings.md) for the
bindings and the precedence.

A handler can answer a request with MQTT 5 request and response. It reads `responseTopic` and
`correlationData` from the message and publishes the answer on the response topic. This example needs a
`devices/request` topic in the specification.

```javascript
import { app } from 'mokapi'

export default function() {
    // Answer on the response topic of the request and return its correlation data
    app.mqtt().topic('devices/request').message((message) => {
        if (message.responseTopic) {
            app.mqtt().publish(message.responseTopic, {
                value: 'pong',
                qos: 1,
                correlationData: message.correlationData
            })
        }
    })
}
```

An MQTT 3.1.1 client receives the messages without properties. A `qos` other than 0, 1 or 2 throws
`invalid qos: expected 0, 1 or 2`. The response topic needs a topic in the specification, as every topic that
you publish to.

## Publish invalid messages

To test how a client handles a broken message, publish one that violates the schema. `publish()` with
`value` sends the string as it is and skips the validation against the AsyncAPI specification. With `data`,
Mokapi validates the message and rejects an invalid one.

```javascript
import { app } from 'mokapi'

export default function() {
    // value is published as written, without validation against the AsyncAPI schema
    app.http().post('/sensors/battery/invalid', (req, res) => {
        app.mqtt().publish('sensors/battery', { value: '{"sensorId": "b1", "level": "low"}' })
        res.statusCode = 204
    })
}
```

Subscribe, trigger the endpoint from another terminal:

```bash
mosquitto_sub -h localhost -p 1883 -t sensors/battery -v
```

```bash
curl -X POST http://localhost:3000/sensors/battery/invalid
```

The subscriber gets the message, although `level` is not an integer:

```
sensors/battery {"sensorId": "b1", "level": "low"}
```

A client that publishes the same payload doesn't get this far. Mokapi rejects it:

```bash
mosquitto_pub -h localhost -p 1883 -V mqttv5 -q 1 -t sensors/battery -m '{"sensorId": "b1", "level": "low"}'
```

The PUBACK (QoS 1) or PUBREC (QoS 2) carries the reason code 153 (Payload format invalid) and a reason string:

```
Warning: Publish 1 failed: Payload format invalid.
Validation error count 1: #/level/type: invalid type, expected integer but got string
```

A client sees a rejection only with QoS 1 or 2 and MQTT 5. With QoS 0 there is no acknowledgement, and MQTT 3.1.1 has no
reason codes. The message log lists the rejected message with the error, see
[Rejected messages](/docs/mqtt/dashboard.md#rejected-messages). Mokapi also rejects messages that break
the bindings, see [Checks on client messages](/docs/mqtt/bindings.md#checks-on-client-messages).

## See it in the dashboard

Every message that your script publishes or a client sends appears in the message log, see
[Message log](/docs/mqtt/dashboard.md#message-log). Select a message and open the **Details** sub tab to see
which event handlers ran for it. For the message on `sensors/pressure`, the handler that rounded the value is
listed there, and for the reading of 35, the handler that logged the alert. Each handler lists its tags. Mokapi
sets some itself, such as the event type, and you can add your own with the `tags` option, for example
`app.mqtt().topic('sensors/pressure').message(handler, { tags: { owner: 'weather' } })`.
See [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

Select a message to see its QoS, and the MQTT 5 properties that are set, see [Message details](/docs/mqtt/dashboard.md#message-details). Messages that your script published have the client `mokapi-script` and link to the script. The retained status
shows a **Retained** badge. The broken battery reading is listed like any other message, because Mokapi doesn't
validate a message published with `value`.

Jobs, such as the one that publishes the humidity, have their own log, see
[Jobs](/docs/get-started/dashboard.md#jobs).

Messages that a handler publishes are listed in the Timeline below the event that caused them. See [Timeline](/docs/get-started/dashboard.md#timeline).

## Reference

- [MQTT bindings](/docs/mqtt/bindings.md): defaults for QoS, retain and MQTT 5 properties from the specification
- [MqttRouter](/docs/javascript-api/mokapi/app/mqtt-router.md): `app.mqtt()` with `topic()`, `message()` and `publish()`
- [every](/docs/javascript-api/mokapi/every.md): schedule a job
- [sleep](/docs/javascript-api/mokapi/sleep.md): delay a handler
- [`on('mqtt')`](/docs/javascript-api/mokapi/on.md): the event handler API behind `message()`
- [`publish()` from `mokapi/mqtt`](/docs/javascript-api/mokapi-mqtt/publish.md): publish messages with an MQTT client module instead of `app.mqtt()`
