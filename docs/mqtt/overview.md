---
title: Mock MQTT Topics for Testing and Development
description: Mock MQTT brokers and topics using AsyncAPI specification for seamless testing and development of IoT and pub/sub systems
---

# Mocking MQTT with AsyncAPI

Mokapi turns an AsyncAPI specification into a working MQTT mock broker. Rather than simulating real
device hardware or network conditions, Mokapi focuses on message flow: topics, payloads, and the
publish/subscribe contract between your application and the devices or services it talks to. This
removes the need for physical devices or a real broker during development and testing, while still
ensuring your publishers and subscribers strictly adhere to their message contracts.

```yaml
asyncapi: 3.0.0
info:
  title: Sensor Service
  version: 1.0.0

servers:
  mokapi:
    host: 'localhost:1883'
    protocol: mqtt

channels:
  temperatureReading:
    address: 'sensors/temperature'
    messages:
      temperatureEvent:
        payload:
          type: object
          properties:
            sensorId: { type: string }
            value: { type: number }
            unit: { type: string, enum: [celsius, fahrenheit] }
```

``` box=tip title=Recommendation
Ready to dive in? Head over to the MQTT [Quick Start Guide](/docs/mqtt/quick-start.md) and run your first
MQTT mock in seconds.
```

## Why Use Mokapi for MQTT?

Testing IoT and pub/sub systems against real devices or a real broker is slow, hard to reproduce, and
often requires hardware you don't have on hand. Mokapi provides a lightweight, stable MQTT broker built
specifically for local development and CI/CD pipelines.

**Zero infrastructure overhead**: No physical devices, no real broker to install or configure. Mokapi runs as a single binary or container and works out of the box.

**Contract-first validation**: Every message is validated against your schema in real time, catching malformed payloads before they reach your codebase.

**Reproducible test suites**: Mokapi runs entirely in memory, so every test run starts from a clean slate with no retained messages or leftover subscriptions from previous runs.

## Supported Standards

Mokapi integrates with the existing MQTT ecosystem and supports modern industry standards:

**AsyncAPI specifications**: AsyncAPI 2.0 to 2.6 and 3.0 to 3.1, any patch version. Other versions are rejected with `not supported version`.

**Schema formats**: Built-in validation for JSON Schema.

**MQTT protocol**: Compatible with standard MQTT clients (Eclipse Paho, MQTT.js, and others) over MQTT 3.1.1 and 5.0.

## Key Features

### Automated Topic Provisioning

Mokapi reads your AsyncAPI definition and automatically provisions the topics it describes. No manual
setup required, topics are ready to publish and subscribe to as soon as Mokapi starts.

### Dynamic Data Generation

If a subscriber is waiting for messages but no publisher is currently active, Mokapi can generate
realistic mock messages based on your schema. This lets you test subscribers in complete isolation,
without needing a running publisher or a real device.

### Error and Latency Simulation

Use [Mokapi Scripts](/docs/javascript-api/overview.md) to simulate conditions that are difficult to
trigger with real devices:

- Delay the acknowledgment of a message with [`sleep()`](/docs/javascript-api/mokapi/sleep.md) in a [`message()` handler](/docs/mqtt/scripting.md#change-incoming-messages)
- Simulate a sensor that publishes a reading every few seconds with `every()`, see [Publish messages periodically](/docs/mqtt/scripting.md#publish-messages-periodically)
- Send messages that violate the schema, see [Publish invalid messages](/docs/mqtt/scripting.md#publish-invalid-messages)

## Connections and Sessions

Mokapi follows the MQTT rules for how a connection and a session end, so a client under test sees
what it would see on a real broker.

### Keep alive

After the CONNECT, Mokapi closes the connection of a client that sends no packet within 1.5 times
its keep alive. Every packet counts, not only PINGREQ. An MQTT 5 client gets a DISCONNECT with the
reason code 141 (Keep Alive timeout) first, an MQTT 3.1.1 client sees the connection close. A keep alive of
0 turns this off. Then Mokapi notices a lost connection only when the operating system reports it.

The `keepAlive` of the [server binding](/docs/mqtt/bindings.md#server-bindings) is informational,
Mokapi uses the value the client sends.

### Same client id

A client id belongs to one connection. If a second client connects with an id that is already
connected, Mokapi closes the first connection and the new client takes over its session. An MQTT 5
client gets a DISCONNECT with the reason code 142 (Session taken over). Two test clients that share
an id by mistake therefore disconnect each other, as they would on a real broker. Mokapi logs the
client id.

The same id on two servers of one API counts as the same client, because their servers share the sessions.

### Protocol errors

A client may send only one CONNECT per connection. On a second one Mokapi closes the connection, an
MQTT 5 client gets a DISCONNECT with the reason code 130 (Protocol Error) first. Mokapi also closes a
connection that publishes, subscribes, or sends a PINGREQ or an acknowledgement without an accepted CONNECT.

### When a session ends

| Client                                        | Session after the connection ends                            |
|-----------------------------------------------|--------------------------------------------------------------|
| MQTT 3.1.1 with `cleanSession` true           | deleted, the dashboard no longer lists the client            |
| MQTT 3.1.1 with `cleanSession` false          | kept with its subscriptions, QoS 1 and 2 messages are queued |
| MQTT 5 without Session Expiry Interval, or 0  | deleted                                                      |
| MQTT 5 with a Session Expiry Interval         | kept, the interval itself isn't applied                      |

Mokapi doesn't expire a kept session. It lives until Mokapi stops. Messages with QoS 0 are not queued
for a session without a connection.

### Last will

A will is published when the connection ends without a DISCONNECT, for example when the client
crashes, loses its network or runs into the keep alive timeout. It is also published when a new
connection takes over the client id. The will belongs to the connection that sent it: a client that
reconnects without a will has none.

- A DISCONNECT with reason code 0 discards the will. An MQTT 3.1.1 DISCONNECT has no reason, so it
  always discards it.
- An MQTT 5 DISCONNECT with another reason code, for example 4 (Disconnect with Will Message) or
  128, publishes the will.
- When Mokapi stops or you remove the whole API, no will is published.
- When a reload removes one server of an API and the API goes on, Mokapi publishes the wills of the
  clients of that server.
- Mokapi doesn't support the Will Delay Interval of MQTT 5. It publishes the will right away.

Mokapi publishes the will like any other message with the QoS and retain flag of the will. It is
checked against the schema of its topic, `on('mqtt')` handlers see it
(see [Event mqtt](/docs/javascript-api/mokapi/on.md#event-mqtt)) and it appears in the message log.
For MQTT 5, content type, response topic, correlation data and message expiry interval of the will
are passed on. If the topic or the payload no longer matches the specification when the will is published, for
example after a reload, Mokapi logs an error and delivers nothing.

Mokapi publishes a will at most once.

## Next Steps

- [Quick Start Guide](/docs/mqtt/quick-start.md): Run Mokapi and load your first AsyncAPI file.
- [Mokapi CLI](/docs/configuration/static/cli-usage.md): Command-line options and runtime configuration.
- [Scripting MQTT with Mokapi](/docs/mqtt/scripting.md): Publish, change and react to messages with a script.
- [MQTT bindings](/docs/mqtt/bindings.md): Set QoS, retain and MQTT 5 properties in the specification.
- [JavaScript API](/docs/javascript-api/overview.md): Write scripts to control mock behavior dynamically.