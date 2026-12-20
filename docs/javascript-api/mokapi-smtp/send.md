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
| host            | string  | String that contains the URL, name or IP address of the host computer used for SMTP transactions.            |
| mail            | object  | A [MailMessage](/docs/javascript-api/mokapi-smtp/mailmessage.md) that contains the message to send.          |
| auth (optional) | object  | An optional [Auth](/docs/javascript-api/mokapi-smtp/auth.md) object that contains authentication information |
| options (optional) | object | An optional object with settings for this call, for example `timeout`. See [Timeout](#timeout).            |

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

When the time is up, `send()` throws an error `send to <host>:<port> timed out`. Catch it with `try/catch`:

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
        console.log(e.message) // send to foo.bar:25 timed out
    }
}
```

## Examples

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    send('foo.bar', {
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