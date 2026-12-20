---
title: Auth (mokapi/smtp)
description: The Auth object of send() in mokapi/smtp sets PLAIN or LOGIN credentials, so a Mokapi script can send mail to an SMTP server that requires authentication.
---
# Auth

`Auth` is the optional `auth` argument of [`send()`](/docs/javascript-api/mokapi-smtp/send.md) in the
`mokapi/smtp` module. Set either `plain` or `login`. If you set both, `plain` is used.

| Name             | Type   | Description                                                   |
|------------------|--------|---------------------------------------------------------------|
| plain (optional) | object | Authenticates with the PLAIN mechanism. See [plain](#plain)   |
| login (optional) | object | Authenticates with the LOGIN mechanism. See [login](#login)   |

## plain

| Name                | Type   | Description                                         |
|---------------------|--------|-----------------------------------------------------|
| identity (optional) | string | Authorization identity. Usually empty               |
| username            | string | Username of the account                             |
| password            | string | Password of the account                             |

## login

| Name     | Type   | Description             |
|----------|--------|-------------------------|
| username | string | Username of the account |
| password | string | Password of the account |

If the server offers STARTTLS, `send()` upgrades the connection before it authenticates. It doesn't
verify the server certificate.

## Examples

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    send('smtp://localhost:25', {
        from: 'alice@mokapi.io',
        to: 'bob@mokapi.io',
        subject: 'A test mail',
        body: 'Hello Bob'
    }, { plain: { username: 'alice', password: 'secret' } })
}
```

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    send('smtp://localhost:25', {
        from: 'alice@mokapi.io',
        to: 'bob@mokapi.io',
        subject: 'A test mail',
        body: 'Hello Bob'
    }, { login: { username: 'alice', password: 'secret' } })
}
```
