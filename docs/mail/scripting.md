---
title: Scripting mail with Mokapi
description: Use Mokapi Scripts to send mails on an HTTP request or on a schedule, fill mailboxes at startup, change incoming mails and answer them automatically.
---
# Scripting mail with Mokapi

A Mokapi Script controls what your mocked mail server does beyond what the mail configuration describes. It
can send mails when something happens, fill mailboxes before your tests start, change the mails that clients
send and answer them.

## Setup

The examples on this page share one mail configuration, one OpenAPI specification and one script. The mail
configuration defines three mailboxes. Their `username` and `password` are the login for IMAP and for sending
over SMTP, so the commands below use `alice:secret`, `bob:secret` and `support:secret`.

```yaml tab=mail.yml
mail: '1.0'
info:
  title: Mail Server
servers:
  smtp:
    host: localhost:2525
    protocol: smtp
  imap:
    host: localhost:1143
    protocol: imap
mailboxes:
  alice@example.com:
    username: alice
    password: secret
  bob@example.com:
    username: bob
    password: secret
  support@example.com:
    username: support
    password: secret
settings:
  autoCreateMailbox: false
```

```yaml tab=openapi.yml
openapi: 3.0.0
info:
  title: Backend
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /password-reset:
    post:
      description: Starts a password reset, the backend notifies the user by mail
      responses:
        '204':
          description: Reset mail sent
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, every } from 'mokapi'` at the top and move the code of every task into the one
`export default function()` that the script exports. Start Mokapi with both specifications and the script:

```bash
mokapi mail.yml openapi.yml script.js
```

Mokapi starts the SMTP server on `localhost:2525`, the IMAP server on `localhost:1143` and the HTTP server on
`localhost:3000`. The ports need no root privileges.

## Send a mail on an HTTP request

An HTTP endpoint of your script sends a mail. This is useful when your application under test expects a mail
that a backend would normally send, such as a password reset. `app.http()` matches the path against the
OpenAPI specification, so `POST /password-reset` must exist there.

```javascript
import { app } from 'mokapi'

export default function() {
    // An HTTP request sends a mail, like the notification of a backend
    app.http().post('/password-reset', (req, res) => {
        app.mail().send({
            from: [{ address: 'support@example.com' }],
            to: [{ address: 'alice@example.com' }],
            subject: 'Reset your password',
            body: 'Use the link to choose a new password.'
        })
        res.statusCode = 204
    })
}
```

Send the request:

```bash
curl -X POST http://localhost:3000/password-reset
```

The request returns `204 No Content`. The mail is now in the INBOX of alice. List the mail numbers over IMAP:

```bash
curl 'imap://localhost:1143/INBOX' -u alice:secret -X 'SEARCH ALL'
```

```
* SEARCH 1 2 3
```

The newest mail has the highest number. Mails 1 and 2 come from the next two tasks, which deliver mails when
the script runs. Your numbers depend on how long Mokapi has been running. Read the newest mail:

```bash
curl 'imap://localhost:1143/INBOX;MAILINDEX=3' -u alice:secret
```

```
date: 29-Nov-2026 22:06:59 +0100
subject: Reset your password
from: support@example.com
to: alice@example.com
message-id: 20261129-220659.340-58774@MacBookPro.fritz.box
content-type: 

Use the link to choose a new password.
```

## Fill mailboxes at startup

`send()` in the default function puts a mail into a mailbox when the script runs, so the INBOX already has
mails when your tests start. `send()` delivers the mail straight into the mailbox, no SMTP connection needed.

```javascript
import { app } from 'mokapi'

export default function() {
    // A mail is already in the INBOX when the mock starts
    app.mail().send({
        from: [{ address: 'bob@example.com' }],
        to: [{ address: 'alice@example.com' }],
        subject: 'Welcome',
        body: 'Nice to have you on board.'
    })
}
```

Read the mail without any request before:

```bash
curl 'imap://localhost:1143/INBOX;MAILINDEX=1' -u alice:secret
```

```
date: 29-Nov-2026 22:06:58 +0100
subject: Welcome
from: bob@example.com
to: alice@example.com
message-id: 20261129-220658.526-58774@MacBookPro.fritz.box
content-type: 

Nice to have you on board.
```

When Mokapi reloads the script, for example after you save the file, the default function runs again and
sends the mail again.

## Send mails on a schedule

A job delivers a mail on a schedule, for example to test how an IMAP client polls for new mail. `every()`
runs when the script runs and then once per interval.

```javascript
import { app, every } from 'mokapi'

export default function() {
    // A job sends a mail every 10 seconds, the first one when the script runs
    every('10s', () => {
        app.mail().send({
            from: [{ address: 'support@example.com' }],
            to: [{ address: 'alice@example.com' }],
            subject: 'Daily digest',
            body: 'Nothing new today.'
        })
    })
}
```

Every 10 seconds, the INBOX of alice has one more mail with the subject `Daily digest`:

```bash
curl 'imap://localhost:1143/INBOX' -u alice:secret -X 'SEARCH ALL'
```

```
* SEARCH 1 2 3 4
```

## Change incoming mails

A `message()` handler runs for every mail that a mailbox receives, before Mokapi stores it. The handler can
change the mail. In this example, it adds a `[mock]` prefix to the subject of every mail to bob.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler changes mails to bob before they are stored
    app.mail().mailbox('bob@example.com').message((mail) => {
        mail.subject = `[mock] ${mail.subject}`
    })
}
```

`mailbox('bob@example.com')` limits the handler to this mailbox, so the mails of the other tasks stay as they
are. Save the mail as `mail.txt`:

```
From: alice@example.com
To: bob@example.com
Subject: Hello Bob

See you tomorrow.
```

Send it over SMTP as alice. A mailbox with a `username` needs authentication as sender:

```bash
curl smtp://localhost:2525 --mail-from alice@example.com --mail-rcpt bob@example.com --upload-file mail.txt --user alice:secret
```

Read the mail of bob:

```bash
curl 'imap://localhost:1143/INBOX' -u bob:secret -X 'SEARCH ALL'
curl 'imap://localhost:1143/INBOX;MAILINDEX=1' -u bob:secret
```

```
* SEARCH 1
```

```
date: 29-Nov-2026 22:07:10 +0100
subject: [mock] Hello Bob
from: alice@example.com
to: bob@example.com
message-id: 20261129-220710.449-58774@MacBookPro.fritz.box
content-type: 

See you tomorrow.
```

The envelope stays fixed. If a handler changes `to`, `cc` or `bcc`, only the headers of the stored mail
change. Delivery still uses the recipients from the SMTP transaction.

``` box=info title="Scripts can't reject a mail"
A handler changes a mail, but it can't reject one. To make the SMTP server reject mails by sender,
recipient, subject or body, use [mail rules](/docs/mail/rules.md).
```

## Answer mails automatically

A handler on the mailbox of support answers every mail with a reply. `sendAsync()` delivers the reply, and
`to: mail.from` sends it to the sender of the mail.

```javascript
import { app } from 'mokapi'

export default function() {
    // A handler answers every mail to support. Use sendAsync() in a handler, and
    // send the reply to the sender, not to support, so the handler doesn't answer itself
    app.mail().mailbox('support@example.com').message(async (mail) => {
        await app.mail().sendAsync({
            from: [{ address: 'support@example.com' }],
            to: mail.from,
            subject: `Re: ${mail.subject}`,
            body: 'We received your request.'
        })
    })
}
```

``` box=info title="Use sendAsync() in handlers"
A synchronous `send()` runs the handlers of the delivered mail right away, so handlers that send to each
other can block. Use `sendAsync()` inside a handler, see [send](/docs/javascript-api/mokapi/app/mail-router.md#send).
Also make sure that a reply doesn't trigger the handler again. Here, the handler is limited to the mailbox of
support and the reply goes to the sender, so it never answers itself.
```

Save this mail as `mail.txt`:

```
From: alice@example.com
To: support@example.com
Subject: Help

My login doesn't work.
```

Send it as alice. The reply lands in her INBOX:

```bash
curl smtp://localhost:2525 --mail-from alice@example.com --mail-rcpt support@example.com --upload-file mail.txt --user alice:secret
curl 'imap://localhost:1143/INBOX' -u alice:secret -X 'SEARCH ALL'
```

```
* SEARCH 1 2 3 4 5
```

Read the newest mail:

```bash
curl 'imap://localhost:1143/INBOX;MAILINDEX=5' -u alice:secret
```

```
date: 29-Nov-2026 22:07:10 +0100
subject: Re: Help
from: support@example.com
to: alice@example.com
message-id: 20261129-220710.507-58774@MacBookPro.fritz.box
content-type: 

We received your request.
```

The mail of alice stays in the INBOX of support (`* SEARCH 1` for `-u support:secret`), and alice gets exactly
one reply.

## See it in the dashboard

Every mail that a client sends or your script delivers appears in the mail log, see
[Mail log](/docs/mail/dashboard.md#mail-log). Select a mail and open the **Details** sub tab to see which
event handlers ran for it, see [Mail details](/docs/mail/dashboard.md#mail-details). For the mail to bob, the
handler that added the prefix is listed there, and for the mail to support, the handler that sent the reply.
Each handler lists its tags. Mokapi sets some itself, such as the event type, and you can add your own with the
`tags` option, for example `app.mail().mailbox('bob@example.com').message(handler, { tags: { owner: 'qa' } })`.
See [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

Jobs, such as the one that sends the digest, have their own log, see
[Jobs](/docs/get-started/dashboard.md#jobs).

## Reference

- [MailRouter](/docs/javascript-api/mokapi/app/mail-router.md): `app.mail()` with `mailbox()`, `message()`, `send()` and `sendAsync()`
- [every](/docs/javascript-api/mokapi/every.md): schedule a job
- [`on('smtp')`](/docs/javascript-api/mokapi/on.md): the event handler API behind `message()`
- [`mokapi/smtp`](/docs/javascript-api/mokapi-smtp/send.md): send mails to an SMTP server with a client module instead of `app.mail()`
