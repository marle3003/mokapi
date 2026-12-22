---
title: Scripting Kafka with Mokapi
description: Use Mokapi Scripts to produce Kafka messages on an HTTP request or a schedule, change or answer incoming messages and send invalid ones to test consumers.
---
# Scripting Kafka with Mokapi

A Mokapi Script controls what your mocked Kafka cluster does beyond what the AsyncAPI specification
describes. It can produce messages when something happens, change or answer the messages that producers
send, and write messages that break the schema.

## Setup

The examples on this page share one AsyncAPI specification, one OpenAPI specification and one script.
The AsyncAPI specification defines five topics, and each task below uses its own topic.

```yaml tab=asyncapi.yml
asyncapi: 3.0.0
info:
  title: Order Service
  version: 1.0.0
servers:
  broker:
    host: localhost:9092
    protocol: kafka
defaultContentType: application/json
channels:
  orders:
    address: orders
    bindings: { kafka: { partitions: 1 } }
    messages:
      order:
        payload:
          type: object
          required: [id, product]
          properties:
            id: { type: integer }
            product: { type: string }
  stock-levels:
    address: stock-levels
    bindings: { kafka: { partitions: 1 } }
    messages:
      stockLevel:
        payload:
          type: object
          required: [product, quantity]
          properties:
            product: { type: string }
            quantity: { type: integer }
  payments:
    address: payments
    bindings: { kafka: { partitions: 1 } }
    messages:
      payment:
        payload:
          type: object
          required: [orderId, amount, currency]
          properties:
            orderId: { type: integer }
            amount: { type: number }
            currency: { type: string }
  order-placed:
    address: order-placed
    bindings: { kafka: { partitions: 1 } }
    messages:
      orderPlaced:
        payload:
          type: object
          required: [orderId]
          properties:
            orderId: { type: integer }
  order-confirmed:
    address: order-confirmed
    bindings: { kafka: { partitions: 1 } }
    messages:
      orderConfirmed:
        payload:
          type: object
          required: [orderId, status]
          properties:
            orderId: { type: integer }
            status: { type: string }
operations:
  sendOrders:
    action: send
    channel: { $ref: '#/channels/orders' }
  sendStockLevels:
    action: send
    channel: { $ref: '#/channels/stock-levels' }
  receivePayments:
    action: receive
    channel: { $ref: '#/channels/payments' }
  receiveOrderPlaced:
    action: receive
    channel: { $ref: '#/channels/order-placed' }
  sendOrderConfirmed:
    action: send
    channel: { $ref: '#/channels/order-confirmed' }
```

```yaml tab=openapi.yml
openapi: 3.0.0
info:
  title: Order Gateway
  version: 1.0.0
servers:
  - url: http://localhost
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [id, product]
              properties:
                id:
                  type: integer
                product:
                  type: string
      responses:
        '204':
          description: Order sent to Kafka
  /orders/invalid:
    post:
      description: Sends an order that doesn't match the schema, on purpose
      responses:
        '204':
          description: Order sent to Kafka without validation
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, every } from 'mokapi'` at the top and move the code of every task into the one
`export default function()` that the script exports. Start Mokapi with both specifications and the script:

```bash
mokapi asyncapi.yml openapi.yml script.js
```

Mokapi starts the Kafka broker on `localhost:9092` and the HTTP server on `localhost:80`.

## Produce a message on an HTTP request

An HTTP endpoint of your script produces a message to a topic. This is useful when your application under
test consumes events that another system would normally send. `app.http()` matches the path against the
OpenAPI specification, so `POST /orders` must exist there.

```javascript
import { app } from 'mokapi'

export default function() {
    // An HTTP request produces a Kafka message
    app.http().post('/orders', (req, res) => {
        const order = req.body
        app.kafka().produce('orders', { key: String(order.id), data: order })
        res.statusCode = 204
    })
}
```

Send an order and read the topic:

```bash
curl -X POST http://localhost/orders -H 'Content-Type: application/json' -d '{"id": 1, "product": "keyboard"}'
kcat -C -b localhost:9092 -t orders -o beginning -e -f 'key=%k value=%s\n'
```

The request returns `204 No Content`, and the topic `orders` contains the message:

```
key=1 value={"id":1,"product":"keyboard"}
```

## Produce messages periodically

A job produces a message on a schedule, for example to simulate a sensor or a stock feed. `every()` runs
immediately and then once per interval.

```javascript
import { app, every } from 'mokapi'

export default function() {
    // A job produces a message every 10 seconds
    every('10s', () => {
        app.kafka().produce('stock-levels', {
            data: { product: 'keyboard', quantity: Math.floor(Math.random() * 100) }
        })
    })
}
```

Read the first message from the topic:

```bash
kcat -C -b localhost:9092 -t stock-levels -o beginning -c 1 -f '%s\n'
```

The topic `stock-levels` receives a new message every 10 seconds. The quantity differs each time:

```
{"product":"keyboard","quantity":47}
```

## Change incoming messages

A `message()` handler runs for every message that a producer sends to the topic, before Mokapi stores it.
The handler can change the value and the headers. In this example, it writes the currency in upper case
and copies the key into a `correlationId` header.

`message.value` is a string, so the handler parses and stringifies JSON. `message.headers` can be `null`,
that's why the example spreads it into a new object.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler changes messages before they are stored
    app.kafka().topic('payments').message((message) => {
        const payment = JSON.parse(message.value)
        payment.currency = payment.currency.toUpperCase()
        message.value = JSON.stringify(payment)
        message.headers = { ...message.headers, correlationId: message.key }
    })
}
```

Produce a message with a lower case currency and read it back:

```bash
echo 'order-7:{"orderId": 7, "amount": 9.5, "currency": "eur"}' | kcat -P -b localhost:9092 -t payments -K:
kcat -C -b localhost:9092 -t payments -o beginning -e -f 'key=%k headers=%h value=%s\n'
```

The stored message has the changed value and the new header:

```
key=order-7 headers=correlationId=order-7 value={"orderId":7,"amount":9.5,"currency":"EUR"}
```

Mokapi validates the message again after the handler ran. If the handler changes the value so that it no
longer matches the schema, the producer gets an `InvalidRecord` error.

## Reply on another topic

A handler on one topic produces a message to another topic. This simulates a downstream service, for example
one that confirms every placed order.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler replies on another topic. topic('order-placed') limits it to this topic,
    // app.kafka().message() would also run for the reply on 'order-confirmed'
    app.kafka().topic('order-placed').message((message) => {
        const placed = JSON.parse(message.value)
        app.kafka().produce('order-confirmed', {
            key: message.key,
            data: { orderId: placed.orderId, status: 'confirmed' }
        })
    })
}
```

`topic('order-placed')` limits the handler to this topic. `app.kafka().message()` would also run for the
reply on `order-confirmed`.

```` box=info title="Reply on the same topic"
A `message()` handler may also produce to its own topic. Mokapi stores the reply before the original record,
so the reply gets the lower offset. The handler runs for the reply as well, so it needs a guard. Without one,
it triggers itself again and never stops.

```javascript
app.kafka().topic('loop').message((message) => {
    if (message.key === 'reply') return
    app.kafka().produce('loop', { key: 'reply', data: { x: 1 } })
})
```
````

Place an order and read the reply:

```bash
echo 'order-3:{"orderId": 3}' | kcat -P -b localhost:9092 -t order-placed -K:
kcat -C -b localhost:9092 -t order-confirmed -o beginning -e -f 'key=%k value=%s\n'
```

The topic `order-confirmed` contains the reply with the same key:

```
key=order-3 value={"orderId":3,"status":"confirmed"}
```

## Produce invalid messages

To test how a consumer handles a broken message, write one that violates the schema. `produce()` with
`value` writes the string as it is and skips the validation against the AsyncAPI specification. With
`data`, Mokapi validates the message and rejects an invalid one.

```javascript
import { app } from 'mokapi'

export default function() {
    // value is stored as written, without validation against the AsyncAPI schema
    app.http().post('/orders/invalid', (req, res) => {
        app.kafka().produce('orders', { key: 'broken', value: '{"id": "not-a-number"}' })
        res.statusCode = 204
    })
}
```

Trigger the endpoint and read the topic:

```bash
curl -X POST http://localhost/orders/invalid
kcat -C -b localhost:9092 -t orders -o beginning -e -f 'key=%k value=%s\n'
```

The topic contains the message, although `id` is not an integer:

```
key=broken value={"id": "not-a-number"}
```

A producer that sends the same payload through Kafka doesn't get this far. Mokapi rejects it with the
error `Broker failed to validate record`:

```bash
echo 'broken:{"id": "not-a-number"}' | kcat -P -b localhost:9092 -t orders -K:
```

## See it in the dashboard

Every message that your script produces or a producer sends appears in the message log, see
[Message log](/docs/kafka/dashboard.md#message-log). Select a message and open the **Details** sub tab to see
which event handlers ran for it. For the message on `payments`, the handler that changed the currency is listed there.
Each handler lists its tags. Mokapi sets some itself, such as the event type, and you can add your own with
the `tags` option, for example `app.kafka().topic('payments').message(handler, { tags: { owner: 'billing' } })`.
See [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

The broken order is listed like any other message, because Mokapi doesn't validate a message written with
`value`. Its value shows the string as written.

Jobs, such as the one that produces the stock levels, have their own log, see
[Jobs](/docs/get-started/dashboard.md#jobs).

Messages that a handler produces are listed in the Timeline below the event that caused them. See [Timeline](/docs/get-started/dashboard.md#timeline).

## Reference

- [KafkaRouter](/docs/javascript-api/mokapi/app/kafka-router.md): `app.kafka()` with `message()` and `produce()`
- [KafkaTopic](/docs/javascript-api/mokapi/app/kafka-topic.md): `topic()` to work with a single topic
- [Kafka Produce Types](/docs/javascript-api/mokapi/app/kafka-produce.md): `data`, `value`, `key` and `headers`
- [every](/docs/javascript-api/mokapi/every.md): schedule a job
- [sleep](/docs/javascript-api/mokapi/sleep.md): delay a handler
- [`on('kafka')`](/docs/javascript-api/mokapi/on.md): the event handler API behind `message()`
- [`mokapi/kafka`](/docs/javascript-api/mokapi-kafka/produce.md): produce messages with a Kafka client module instead of `app.kafka()`
