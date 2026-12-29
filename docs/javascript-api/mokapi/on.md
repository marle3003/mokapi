---
title: on( event, handler, [args] )
description: Use on() in a Mokapi script to attach a handler to http, kafka, mqtt, ldap or smtp events, change responses and react to incoming requests.
---
# on( event, handler, [args] )

Attaches an event handler for the given event.

| Parameter        | Type     | Description                                                                                                        |
|------------------|----------|--------------------------------------------------------------------------------------------------------------------|
| event            | string   | Event type such as `http`, `kafka`, `mqtt`, `ldap` or `smtp`                                                       |
| handler          | function | An [EventHandler](/docs/javascript-api/mokapi/eventhandler/eventhandler.md) to execute when the event is triggered |
| args (optional)  | object   | [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md) object contains additional event arguments.     | 

``` box=tip url=[See app](/docs/javascript-api/mokapi/app/overview.md)
To handle specific paths, operations, topics or channels, the `app` routers are often shorter:
`app.http().get('/echo', handler)` instead of checking `request.url.path` inside an `on('http')` handler.
```

## Return value and the dashboard

An HTTP handler can return a boolean. The return value and the
[`track`](/docs/javascript-api/mokapi/eventhandler/eventargs.md) option decide whether Mokapi records the
handler with **Show request/response** in the dashboard. The [Trace](/docs/http/dashboard.md#trace) of the
request lists every handler that was called, whether Mokapi recorded it or not.

## Event mqtt

`on('mqtt', handler)` runs for every message that is published to a topic of an MQTT API, whether a client
sent it or a script published it with [`publish()`](/docs/javascript-api/mokapi-mqtt/publish.md) or
[`app.mqtt().publish()`](/docs/javascript-api/mokapi/app/mqtt-router.md#publish). The handler runs before Mokapi
retains the message and delivers it to the subscribers. The handler also runs when Mokapi publishes the
[last will](/docs/mqtt/overview.md#last-will) of a client. Such a message has the QoS and retain flag of the will, and the handler can
publish messages itself. The message has these fields:

| Name                  | Type           | Description                                                                                                  |
|-----------------------|----------------|--------------------------------------------------------------------------------------------------------------|
| api                   | string         | Name of the MQTT API (`info.title`). Read-only                                                               |
| topic                 | string         | Topic the message was published to. Read-only                                                                |
| value                 | string         | Message payload                                                                                              |
| retain                | boolean        | Whether the broker retains the message                                                                       |
| qos                   | number         | Quality of service of the message (0, 1 or 2). Read-only, changing it has no effect                          |
| contentType           | string         | MQTT 5 content type. An empty string means not set                                                           |
| responseTopic         | string         | MQTT 5 response topic. An empty string means not set                                                         |
| correlationData       | string         | MQTT 5 correlation data as UTF-8 string. An empty string means not set                                       |
| messageExpiryInterval | number or null | Lifetime of the message in seconds as received, `null` if not set. Set `null` to remove it                   |

Mokapi applies the changes to `value`, `retain`, `contentType`, `responseTopic`, `correlationData` and
`messageExpiryInterval` to the message. After the handlers ran, Mokapi validates `value` against the message
schemas of the topic. A message that no longer matches is rejected and not delivered. The exception is a
message that a script published with `value`, which Mokapi never validates.

The handler can return a boolean: Mokapi logs the execution of the handler in the dashboard if it returns `true`.
Without a return value, Mokapi logs it when the handler changed the message. A handler that returns `false`
(and writes nothing with `console.log`) is not logged, and Mokapi discards its changes to the message.

```javascript
import { on } from 'mokapi'

export default function() {
    on('mqtt', (message) => {
        if (message.topic !== 'home/request') {
            return
        }
        console.log(`QoS ${message.qos}, reply to ${message.responseTopic}`)
        message.responseTopic = 'home/reply'
    })
}
```

To handle the messages of one topic or one MQTT API, use the
[MqttRouter](/docs/javascript-api/mokapi/app/mqtt-router.md): `app.api('Smart Home').mqtt().topic('home/request').message(handler)`.
The bytes of `correlationData` that aren't valid UTF-8 don't survive a round trip through JavaScript unchanged,
see [MQTT bindings](/docs/mqtt/bindings.md#correlationdata-is-a-string).

## Event smtp

`on('smtp', handler)` runs for every mail a mail API accepts, whether it was received over SMTP or
delivered with [`send()`](/docs/javascript-api/mokapi/app/mail-router.md#send). The handler runs
before the mail is stored and can change it. The mail has these fields:

| Name                 | Type         | Description                                    |
|----------------------|--------------|------------------------------------------------|
| api                  | string       | Name of the mail API (`info.title`)            |
| server               | string       | Name of the SMTP server that received the mail |
| sender (optional)    | Address      | Value of the `Sender` header                   |
| from                 | Address[]    | Addresses of the `From` header                 |
| to                   | Address[]    | Primary recipients                             |
| replyTo (optional)   | Address[]    | Addresses of the `Reply-To` header             |
| cc (optional)        | Address[]    | Carbon copy recipients                         |
| bcc (optional)       | Address[]    | Blind carbon copy recipients                   |
| messageId            | string       | Unique ID of the mail                          |
| inReplyTo (optional) | string       | Message ID of the mail this mail replies to    |
| time                 | Date         | Date of the mail                               |
| subject              | string       | Subject of the mail                            |
| contentType          | string       | MIME type of the body                          |
| encoding             | string       | Content transfer encoding                      |
| body                 | string       | Body of the mail                               |
| attachments          | Attachment[] | Attachments of the mail                        |

To handle the mails of one mail API or one mailbox, use the
[MailRouter](/docs/javascript-api/mokapi/app/mail-router.md): `app.api('Mail Server').mail().mailbox('alice@example.com').message(handler)`.

## Event ldap

`on('ldap', handler)` runs for every LDAP search. The handler receives the search request and the
response, and can replace `response.results`, `response.status` and `response.message`.

| Name              | Type     | Description                                                                |
|-------------------|----------|----------------------------------------------------------------------------|
| api               | string   | Name of the LDAP API (`info.title`)                                        |
| baseDN            | string   | Base DN of the search                                                      |
| scope             | number   | `0` base object, `1` single level, `2` whole subtree                       |
| dereferencePolicy | number   | Alias dereference policy                                                   |
| sizeLimit         | number   | Maximum number of entries to return                                        |
| timeLimit         | number   | Maximum time in seconds                                                    |
| typesOnly         | boolean  | Only retrieve attribute names, not their values                            |
| filter            | string   | String representation of the search filter                                 |
| attributes        | string[] | Attributes to return                                                       |

To handle the requests of one LDAP API or one DN subtree, or to handle other operations such as
bind, add or delete, use the [LdapRouter](/docs/javascript-api/mokapi/app/ldap-router.md):
`app.api('Company LDAP').ldap().dn('ou=people,dc=example,dc=com').search(handler)`.

## Example Echo Server

```javascript tab=echo.js
import { on } from 'mokapi'

export default function() {
    on('http', function(request, response) {
        if (request.url.path === '/echo') {
            response.data = {
                url: request.url.toString(),
                body: request.body,
            }
        }
    })
}
```

```yaml tab=echo.yaml
openapi: 3.0.0
info:
  title: Echo Server
  version: '1.0'
servers:
 - url: /echo
paths:
  /:
    post:
      summary: Echoes the contents of the request body.
      requestBody: 
       content: 
        '*/*':
         schema:
          type: string
      responses:
        "200":
          description: the echo response
          content:
            application/json:
              schema:
                type: object
```

## Effects in the dashboard

What a handler produces, such as a Kafka message or a request with `mokapi/http`, appears in the [Timeline](/docs/get-started/dashboard.md#timeline) as a chain below the event that ran the handler. This includes effects that start later in a `setTimeout` callback or after an `await`. Effects of Lua scripts don't appear.
