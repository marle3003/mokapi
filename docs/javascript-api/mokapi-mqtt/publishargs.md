---
title: PublishArgs
description: PublishArgs sets topic, value, QoS, retain and MQTT 5 properties of a message that publish() from mokapi/mqtt sends in a Mokapi script.
---
# PublishArgs

PublishArgs is an object used by the [publish](/docs/javascript-api/mokapi-mqtt/publish.md) and `publishAsync` functions.

| Name                             | Type    | Description                                                                                                                                                      |
|----------------------------------|---------|------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| cluster (optional)               | string  | MQTT cluster name (AsyncAPI `info.title`). Used when the topic name is not unique.                                                                               |
| topic (optional)                 | string  | MQTT topic name. Set it: without a topic, `publish()` throws an error such as `ambiguous topic . Specify the cluster`.                                                            |
| messageId (optional)             | string  | Key of the message under `channels.<channel>.messages` in the AsyncAPI specification. Mokapi generates the payload from this message. An unknown key throws an error such as `message 'alarm' not found in channel 'sensors/events'`. |
| value (optional)                 | string  | Message payload, written as is and *not* validated against the schema. Other types are converted to a string, so use `JSON.stringify()` for objects. `null` publishes an empty payload. If not set, Mokapi generates a payload. |
| retain (optional)                | boolean | If `true`, the broker keeps the message and delivers it to new subscribers. Default: the `retain` of the operation binding, otherwise `false`.                    |
| qos (optional)                   | number  | Quality of service: 0, 1 or 2. Any other value throws `invalid qos: expected 0, 1 or 2`. Default: the `qos` of the operation binding, otherwise 0.               |
| messageExpiryInterval (optional) | number  | Lifetime of the message in seconds (MQTT 5), an integer from 0 to 4294967295. Default: the `messageExpiryInterval` of the operation binding.                      |
| contentType (optional)           | string  | MQTT 5 content type, for example `application/json`. Default: the `contentType` of the message binding, otherwise the `contentType` of the message.             |
| responseTopic (optional)         | string  | MQTT 5 topic on which the receiver should respond. Default: the `responseTopic` of the message binding.                                                          |
| correlationData (optional)       | string  | MQTT 5 data the receiver returns with its response, sent as UTF-8. Default: the `correlationData` of the message binding.                                        |
| retry (optional)                 | object  | [Retry](/docs/javascript-api/mokapi/app/retry.md) settings, used when the topic is not yet available.                                                           |

An option that is `undefined` or `null` counts as not set, so the binding of the specification applies.
Only `value` treats `null` differently: it publishes an empty payload. With `retain: true`, an empty
payload deletes the retained message of the topic, as the MQTT specification defines.

MQTT 3.1.1 subscribers don't receive the MQTT 5 properties. See [MQTT bindings](/docs/mqtt/bindings.md)
for the order in which Mokapi takes the values.

## Example

```javascript tab=mqtt.js
import { publish } from 'mokapi/mqtt'

export default function() {
    publish({
        cluster: 'Sensor Service',
        topic: 'sensors/temperature',
        retain: true,
        qos: 1,
        value: JSON.stringify({ sensorId: 's1', value: 12.3 })
    })
}
```

```yaml tab=mqtt.yaml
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
  temperature:
    address: sensors/temperature
    messages:
      reading:
        payload:
          type: object
          required: [sensorId, value]
          properties:
            sensorId: { type: string }
            value: { type: number }
operations:
  receiveTemperature:
    action: receive
    channel: { $ref: '#/channels/temperature' }
```
