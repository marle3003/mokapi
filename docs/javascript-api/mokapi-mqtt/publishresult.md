---
title: PublishResult
description: PublishResult is the object that publish() from mokapi/mqtt returns and contains the broker name, topic and value of the published message.
---
# PublishResult

PublishResult is an object returned by the [publish](/docs/javascript-api/mokapi-mqtt/publish.md) function
and contains information of the published MQTT message. `publishAsync` resolves with the same object.

| Name  | Type   | Description                                                                |
|-------|--------|----------------------------------------------------------------------------|
| api   | string | Name of the MQTT broker (AsyncAPI `info.title`) where the message was published. |
| topic | string | MQTT topic name where the message was published.                           |
| value | string | The value of the published message.                                        |

## Example

```javascript
import { publish } from 'mokapi/mqtt'

export default function() {
    const res = publish({ topic: 'sensors/temperature', value: '21.5' })
    console.log(`message published to ${res.api}/${res.topic}: ${res.value}`)
}
```
