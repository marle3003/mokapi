---
title: Sending webhooks with Mokapi
description: Send webhooks defined in your OpenAPI specification from a Mokapi Script, with query, cookie, header and body validated against the spec.
---
# Sending webhooks with Mokapi

An OpenAPI specification can describe requests that the API sends to other systems in its `webhooks` section.
A Mokapi Script sends such a request with [webhook()](/docs/javascript-api/mokapi/webhook.md). Mokapi builds the
request from the specification, so the receiver gets the query, cookie, header and body that the specification
defines.

Webhooks need OpenAPI 3.1 or later. Mokapi also loads a 3.0 specification with a `webhooks` section and sends the
webhooks, but it logs the warning `webhooks are not supported in OpenAPI 3.0.x, use 3.1 or later: '<title>'`
when it loads the specification.

## Setup

The example sends a webhook after a client added a pet. The specification defines the `POST /pets` endpoint and
the `newPet` webhook with a required query parameter, an optional cookie, a required header and a JSON body.

```yaml tab=openapi.yml
openapi: 3.1.0
info:
  title: Petstore
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /pets:
    post:
      responses:
        '200':
          description: The pet was added
          content:
            application/json:
              schema:
                type: object
                properties:
                  webhookStatus:
                    type: integer
webhooks:
  newPet:
    post:
      parameters:
        - name: event
          in: query
          required: true
          schema:
            type: string
            enum: [created, updated]
        - name: session
          in: cookie
          schema:
            type: string
        - name: X-Signature
          in: header
          required: true
          schema:
            type: string
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                id:
                  type: integer
      responses:
        '202':
          description: received
```

```javascript tab=script.js
import { app, webhook } from 'mokapi'

export default function() {
    // Notify another system after a pet was added
    app.http().post('/pets', (request, response) => {
        const result = webhook('newPet', 'http://localhost:8080/hooks?source=mokapi', {
            query: { event: 'created' },
            cookies: { session: 'abc' },
            headers: { 'X-Signature': 'sig' },
            data: { id: 1 }
        })
        response.data = { webhookStatus: result.statusCode }
    })
}
```

In the script, `http://localhost:8080` stands for the system that receives the webhook. Replace it with the URL of
your receiver. The port `3000` in the specification is the port Mokapi listens on.

Start Mokapi with the specification and the script:

```bash
mokapi openapi.yml script.js
```

## Send the webhook

Add a pet. Mokapi runs the handler, which sends the webhook before the response is returned:

```bash
curl -X POST http://localhost:3000/pets
```

The receiver gets this request:

```
POST /hooks?source=mokapi&event=created
Cookie: session=abc
X-Signature: sig
Content-Type: application/json

{"id":1}
```

The query value `source=mokapi` comes from the URL in the script and stays. `event=created` comes from `query`
and is added. Mokapi takes the `Content-Type` from the specification, because the request body defines only
`application/json`.

The receiver answers with `202`, the only response the webhook defines. `webhook()` returns that status code and the
handler uses it for the response of `POST /pets`:

```json
{"webhookStatus":202}
```

## Validation

Mokapi checks the arguments before it sends the request. The call throws an error and sends nothing if a required
parameter is missing, a value doesn't match its schema or the body is invalid. Without `query: { event: 'created' }`,
the error is:

```
webhook newPet failed: required query parameter event not found
```

The same applies to the response. If the receiver answers with a status code that the webhook doesn't define,
for example `500`, the call throws `no response for '500' specified`.

Values must have the type of the schema. Pass `1` for an `integer`, not `'1'`. Keys in `query`, `cookies` or
`headers` that the webhook doesn't declare are not sent, and Mokapi logs a warning for each. `webhook()` blocks the
handler until the receiver has answered, so a slow receiver delays the response of the handler. The receiver can be your own mock, also a handler of the same script, see [Calls to your own API](/docs/javascript-api/mokapi-http/args.md#calls-to-your-own-api). The
[reference page](/docs/javascript-api/mokapi/webhook.md) lists all arguments and errors.

## Reference

- [webhook](/docs/javascript-api/mokapi/webhook.md): arguments, return value and errors
- [HttpRouter](/docs/javascript-api/mokapi/app/http-router.md): `app.http()` to register the handler
- [Scripting HTTP with Mokapi](/docs/http/scripting.md): more examples for HTTP handlers
