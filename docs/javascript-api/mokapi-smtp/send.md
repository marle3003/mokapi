---
title: send( host, mail, [auth], [options] ) (mokapi/smtp)
description: Use send() from mokapi/smtp in a Mokapi script to send an email to an SMTP server, with optional authentication and timeout, to test a mail workflow.
---
# send( host, mail, [auth], [options] )

Sends an email message to an SMTP server for delivery.

``` box=tip url=[See MailRouter](/docs/javascript-api/mokapi/app/mail-router.md)
To put a mail straight into a mail API without a network connection, use
`app.api('My API').mail().send(message)`. It applies the mail API's rules and limits and needs no SMTP URL.
```

| Parameter       | Type    | Description                                                                                                  |
|-----------------|---------|--------------------------------------------------------------------------------------------------------------|
| host            | string  | URL of the SMTP server including the port, e.g. `smtp://localhost:25`. Use `smtps://` for TLS from the start. See [Host](#host). |
| mail            | object  | A [MailMessage](/docs/javascript-api/mokapi-smtp/mailmessage.md) that contains the message to send.          |
| auth (optional) | object  | An optional [Auth](/docs/javascript-api/mokapi-smtp/auth.md) object that contains authentication information |
| options (optional) | object | An optional object with settings for this call, for example `timeout`. See [Timeout](#timeout).              |

## Host

The host must be a URL with scheme and port, for example `smtp://mail.example.com:25` or
`smtps://mail.example.com:465`. There is no default port. A value like `localhost:25` or `foo.bar`
without a scheme doesn't work.

If the server offers STARTTLS, `send()` uses it. Mokapi doesn't verify the server certificate.

## Bcc

The addresses in `bcc` get the mail like those in `to` and `cc`. Unlike a mail client, `send()`
doesn't remove them from the message: it writes them into a `Bcc:` header, so every recipient and
the Mokapi dashboard see them. That way you can check the Bcc list of a test mail.

## Date

The `time` of the mail sets the `Date:` header. If you leave it out, `send()` uses the time of sending.

## Timeout

The `timeout` option sets the maximum time `send()` may take. It is a number in milliseconds or a
duration string like `'10s'`. The default is 60 seconds. The limit covers connecting and the whole SMTP
conversation. For an `smtps` host it includes the TLS handshake.

A value of `0` or a negative value turns the limit off.

When the time is up, `send()` throws the string `send to <host>:<port> timed out`. Catch it with `try/catch`:

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    try {
        send('smtp://foo.bar:25', {
            from: 'alice@mokapi.io',
            to: 'bob@mokapi.io',
            subject: 'A test mail',
            body: 'Hello Bob'
        }, undefined, { timeout: '10s' })
    } catch (e) {
        console.log(e) // send to foo.bar:25 timed out
    }
}
```

## Returns

| Type      | Description                                                              |
|-----------|--------------------------------------------------------------------------|
| undefined | `send()` returns nothing. It throws an error if the delivery fails.      |

## Examples

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    send('smtp://foo.bar:25', {
        sender: 'carol@mokapi.io',
        from: [{ name: 'Alice', address: 'alice@mokapi.io' },'charlie@mokapi.io'],
        to: [{ name: 'Frank', address: 'frank@mokapi.io' } ],
        cc: [{ address: 'sybil@mokapi.io'}],
        bcc: [ 'bob@mokapi.io' ],
        replyTo: 'charlie@mokapi.io',
        contentType: 'text/html',
        subject: 'A test mail',
        body: '<html><body><h1>Hello</h1>You can send an email messages from Mokapi very easily.</body></html>'
    })
}
```