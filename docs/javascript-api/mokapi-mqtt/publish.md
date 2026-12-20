---
title: publish( [args] )
description: Use publish() from mokapi/mqtt in a Mokapi script to send a message to an MQTT topic with QoS, retain and MQTT 5 properties, and read the result.
---
# publish( [args] )

Publishes a message to an MQTT topic.

`publishAsync( [args] )` takes the same arguments and returns a `Promise<PublishResult>`. It reads the arguments
when you call it, so invalid arguments throw an error at the call. Client errors, such as an unknown topic, reject the promise.

``` box=tip url=[See MqttRouter](/docs/javascript-api/mokapi/app/mqtt-router.md)
You can also publish with `app.mqtt().publish( topic, message )` or
`app.api('My API').mqtt().topic('my-topic').publish( message )`. These variants support API scoping,
method chaining, a `result` callback and `data`, which Mokapi validates against the schema.
```

| Parameter       | Type   | Description                                                                                     |
|-----------------|--------|-------------------------------------------------------------------------------------------------|
| args (optional) | object | [PublishArgs](/docs/javascript-api/mokapi-mqtt/publishargs.md) object contains MQTT publish arguments |

Without `value`, Mokapi generates a payload from the message of the topic and validates it. With `value`,
Mokapi writes the payload as given and doesn't validate it. `publish()` has no `data` argument.

## Returns

| Type   | Description                                                           |
|--------|-----------------------------------------------------------------------|
| object | [PublishResult](/docs/javascript-api/mokapi-mqtt/publishresult.md)    |

## Examples

Publish a value to a topic. Mokapi writes the value as it is.

```javascript
import { publish } from 'mokapi/mqtt'

export default function() {
    const result = publish({
        topic: 'sensors/temperature',
        value: JSON.stringify({ sensorId: 's1', value: 21.5 })
    })
    console.log(`published to ${result.api}/${result.topic}: ${result.value}`)
}
```

Let Mokapi generate a payload that matches the schema. If the cluster has more than one topic,
set `topic`. If more than one cluster has the topic, set `cluster` too.

```javascript
import { publish } from 'mokapi/mqtt'

export default function() {
    publish({ cluster: 'Sensor Service', topic: 'sensors/humidity' })
}
```

Select the message with its key under `channels.<channel>.messages`. Mokapi generates the payload
from that message.

```javascript
import { publish } from 'mokapi/mqtt'

export default function() {
    publish({ topic: 'sensors/events', messageId: 'alarm' })
}
```

Set QoS, the retain flag and MQTT 5 properties. Options you don't set come from the `mqtt` bindings of the
AsyncAPI specification, see [MQTT bindings](/docs/mqtt/bindings.md).

```javascript
import { publish } from 'mokapi/mqtt'

export default function() {
    publish({
        topic: 'home/request',
        value: 'ping',
        qos: 1,
        retain: false,
        messageExpiryInterval: 60,
        responseTopic: 'home/reply',
        correlationData: 'request-1'
    })
}
```

Publish without waiting for the broker.

```javascript
import { publishAsync } from 'mokapi/mqtt'

export default async function() {
    const result = await publishAsync({ topic: 'sensors/temperature', value: '21.5' })
    console.log(result.topic)
}
```

## See Also

- [Scripting MQTT with Mokapi](/docs/mqtt/scripting.md)
- [MQTT bindings](/docs/mqtt/bindings.md)
