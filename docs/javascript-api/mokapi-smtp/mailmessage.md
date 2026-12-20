---
title: MailMessage (mokapi/smtp)
description: MailMessage describes the email you send with send() from mokapi/smtp in a Mokapi script, with addresses, subject, body, Bcc and attachments.
---
# MailMessage

`MailMessage` is the `mail` argument of [`send()`](/docs/javascript-api/mokapi-smtp/send.md) in the
`mokapi/smtp` module. To deliver a mail straight into a mail API instead, see the
[MailMessage of MailRouter](/docs/javascript-api/mokapi/app/mail-router.md#mailmessage).

| Name                   | Type                         | Description                                                                                                                      |
|------------------------|------------------------------|----------------------------------------------------------------------------------------------------------------------------------|
| from                   | string, Address, array       | Addresses of the `From` header. See [Address](#address).                                                                         |
| sender (optional)      | string, Address              | Envelope sender and value of the `Sender` header. Required if `from` has more than one address. Default: the single `from` address |
| to (optional)          | string, Address, array       | Primary recipients                                                                                                               |
| cc (optional)          | string, Address, array       | Carbon copy recipients                                                                                                           |
| bcc (optional)         | string, Address, array       | Blind carbon copy recipients. `send()` writes them into a `Bcc:` header, see [Bcc](/docs/javascript-api/mokapi-smtp/send.md#bcc) |
| replyTo (optional)     | string, Address, array       | Addresses of the `Reply-To` header                                                                                               |
| messageId (optional)   | string                       | Value of the `Message-ID` header. Without it, `send()` writes no `Message-ID` header                                             |
| inReplyTo (optional)   | string                       | Message ID of the mail this mail replies to                                                                                      |
| time (optional)        | Date                         | Value of the `Date` header. Default: the time of sending                                                                         |
| subject                | string                       | Subject of the mail                                                                                                              |
| body                   | string                       | Body of the mail                                                                                                                 |
| contentType (optional) | string                       | MIME type of the body, e.g. `text/html`. Default: `text/plain; charset=UTF-8`                                                    |
| encoding (optional)    | string                       | Value of the `Content-Transfer-Encoding` header, e.g. `base64`. Mokapi does not encode the body, it only sets the header         |
| attachments (optional) | [Attachment](#attachment)[]  | Files to attach. A mail with attachments is sent as `multipart/mixed`                                                            |

The envelope recipients are `to`, `cc` and `bcc`. `send()` throws an error if there is no recipient.

## Address

An address is either a plain string like `'alice@mokapi.io'` or an object. A single address can be
passed without an array.

| Name            | Type   | Description                                |
|-----------------|--------|--------------------------------------------|
| name (optional) | string | Display name, e.g. `Alice`                 |
| address         | string | Email address, e.g. `alice@mokapi.io`      |

## Attachment

| Name                   | Type   | Description                                                                                                                         |
|------------------------|--------|-------------------------------------------------------------------------------------------------------------------------------------|
| name (optional)        | string | File name of the attachment. With `path`, the default is the name of the file                                                       |
| data (optional)        | string | Content of the attachment as string. Mokapi encodes it as base64                                                                    |
| path (optional)        | string | Path of a file to attach. A relative path is resolved against the directory of the script. If set, it is used instead of `data`     |
| contentType (optional) | string | MIME type of the attachment. Default: detected from the content                                                                     |
| disposition (optional) | string | Value of the `Content-Disposition` header, e.g. `inline`. Default: `attachment`                                                     |

## Examples

```javascript
import { send } from 'mokapi/smtp'

export default function() {
    send('smtp://localhost:25', {
        from: { name: 'Alice', address: 'alice@mokapi.io' },
        to: ['bob@mokapi.io', { name: 'Carol', address: 'carol@mokapi.io' }],
        subject: 'Report',
        body: 'The report is attached.',
        attachments: [
            { name: 'notes.txt', data: 'Hello Bob', contentType: 'text/plain' },
            { path: 'report.pdf' }
        ]
    })
}
```
