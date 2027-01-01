---
title: Message
description: The Kafka Message object sets the key, data or value, headers and partition of a message you send with produce() in a Mokapi script.
---
# Message

Message represents a Kafka message used by [produce](/docs/javascript-api/mokapi-kafka/produce.md) function

| Name                 | Type                          | Description                                                                                                                                                                                                                 |
|----------------------|-------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| partition (optional) | number                        | Kafka partition index. If not specified, the message will be written to any partition                                                                                                                                       |
| key  (optional)      | any                           | Kafka message key. If not specified, a random key will be generated based on the topic configuration.                                                                                                                       |
| data (optional)      | any                           | Kafka message data that is validated against schema. If data and value are not specified, a random value will be generated based on the topic configuration. Object will be encoded based on the topic configuration        |
| value (optional)     | string, number, boolean, null | Kafka message value that is *not* validated against schema. `null` writes a record without a value (a tombstone). If value and data are not specified, a random value will be generated based on the topic configuration. Object will be encoded based on the topic configuration |
| messageId (optional) | string                        | Key of the message under `channels.<channel>.messages` in the AsyncAPI specification. Mokapi generates value and key from this message and validates `data` against it. An unknown key throws an error. |
| headers (optional)   | object                        | Kafka message headers.                                                                                                                                                                                                      |

## Example

```javascript tab=kafka.js
import { produce } from 'mokapi/kafka'

export default function() {
    produce({
        topic: 'foo',
        messages: [
            {
                key: 'foo-1',
                data: { foo: 'bar-1' }
            },
            {
                key: 'foo-2',
                value: 'hello mokapi'
            }
        ]
    })
}
```

```javascript tab=message-id.js
import { produce } from 'mokapi/kafka'

export default function() {
    produce({
        topic: 'orders',
        messages: [
            { messageId: 'orderCreated' }
        ]
    })
}
```

```yaml tab=kafka.yaml
asyncapi: '2.0.0'
info:
  title: Example
  version: 1.0.0
servers:
  mokapi:
    url: localhost:9092
    protocol: kafka
channels:
  orders:
    publish:
      message:
        $ref: '#/components/messages/Foo'
    subscribe:
      message:
        $ref: '#/components/messages/Foo'
components:
  messages:
    Foo:
      contentType: application/json
      payload:
        type: object
        properties:
          foo:
            type: string
```