---
title: webhook( name, url, args? )
description: Send a webhook defined in your OpenAPI specification from a Mokapi Script, validate it against the spec and read the response of the receiver.
---
# webhook( name, url, args? )

Sends the request of a webhook from the `webhooks` section of an OpenAPI specification to the given URL and returns
the response of the receiver. Mokapi validates the request against the specification before it sends it and the
response before it returns it. See [Sending webhooks with Mokapi](/docs/http/webhooks.md) for a complete example.

Webhooks need OpenAPI 3.1 or later. A 3.0 specification with webhooks still works, but Mokapi logs a warning when
it loads the specification.

| Parameter | Type        | Description                                                                                         |
|-----------|-------------|-----------------------------------------------------------------------------------------------------|
| name      | string      | Name of the webhook in the `webhooks` section. Must not be empty.                                   |
| url       | string      | URL of the receiver. Query values in the URL are kept. Must not be empty.                           |
| args      | WebhookArgs | (optional) Method, parameters, body and request options. See the table below.                       |

## Arguments

| Name     | Type                 | Description                                                                                                                                                  |
|----------|----------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------|
| method   | string               | HTTP method of the operation. Required if the webhook defines more than one operation.                                                                       |
| data     | any                  | Request body as an object. Mokapi serializes it according to the content type. Use either `data` or `body`.                                                  |
| body     | string               | Request body as a string, sent as is. Use either `data` or `body`.                                                                                           |
| headers  | object               | Header parameters of the webhook. A `Content-Type` selects the request body content.                                                                         |
| query    | object               | Query parameters of the webhook.                                                                                                                             |
| cookies  | object               | Cookie parameters of the webhook. Mokapi sends them in a single `Cookie` header, in the order the specification declares them.                               |
| api      | string               | Name (`info.title`) of the API that defines the webhook. Required if several APIs define a webhook with the same name.                                       |
| timeout  | number &#124; string | Maximum time to wait for the request to complete. A number is interpreted as milliseconds. Default is `60s`. `0` means no timeout.                           |
| insecure | boolean              | If `true`, Mokapi skips the TLS certificate verification. Default is `false`.                                                                                |

### Parameters and values

`headers`, `query` and `cookies` carry the values of the parameters the webhook declares. Mokapi checks them
against the schema of the parameter and serializes them with its `style` and `explode`, so you can pass arrays
and objects as JavaScript values.

- Mokapi validates strictly. A parameter of type `integer` needs a number, the string `'1'` fails. Pass numbers as numbers and
  booleans as booleans.
- A key that the webhook doesn't declare is not sent. Mokapi logs a warning for each one. `Content-Type` in
  `headers` is the exception: it selects the request body content.
- Parameters with `in: path` are ignored, and Mokapi logs a warning. A webhook has no path to fill in, because you
  pass the whole URL.
- A query parameter you pass in `query` replaces the value with the same name in `url`. Other query values of
  the URL stay.
- Parameters defined on the path item apply to all its operations. A parameter of the operation with the same
  location and name overrides the path item.

If you pass `body` or `data` without a `Content-Type` header, Mokapi uses the only content defined for the
request body. If the specification defines several contents, set the `Content-Type` in `headers`.

Without `body` and `data`, Mokapi sends no body and no `Content-Type` if the request body is optional. `data: null`
counts as no body. To send the JSON value `null`, use `body: 'null'`.

## Returns

| Name       | Type   | Description                                                                                                  |
|------------|--------|--------------------------------------------------------------------------------------------------------------|
| statusCode | number | HTTP status code of the response.                                                                            |
| headers    | object | Response headers the specification defines for this status code, plus the `Content-Type` if there is a body. |
| data       | any    | Response body, parsed according to the specification. Not set if the response has no body.                   |

The call blocks until the receiver has answered or the timeout is reached. Other handlers of the script wait
meanwhile, so the receiver should answer fast.

The receiver can be your own mock, also a handler of the same script. While the call waits, the script runs the handlers that this call needs. If that handler uses `await` and hasn't finished when it returns, the call throws an error. See [Calls to your own API](/docs/javascript-api/mokapi-http/args.md#calls-to-your-own-api).

## Dashboard

Mokapi logs every request it sends as an event, also if the call fails. You find the calls in the
**Webhooks** tab of the API, see [Webhooks in the dashboard](/docs/http/dashboard.md#webhooks). The
event contains the request, the response, the duration and the script. If the receiver is unreachable,
the call times out, or the response doesn't match the specification, the event has an `error`. Mokapi
logs nothing if the call fails before it sends the request, for example because the webhook isn't
found or the parameters are invalid.

## Errors

The function throws an error if the webhook can't be sent or the response doesn't match the specification. The
message of errors from the webhook itself starts with `webhook <name> failed:`.

| Error                                                           | Cause                                                                                              |
|-----------------------------------------------------------------|----------------------------------------------------------------------------------------------------|
| `webhook name must not be empty`, `webhook url must not be empty` | `name` or `url` is an empty string.                                                              |
| `webhook not found: <name>`                                     | No loaded specification defines the webhook, or `api` names a specification that doesn't.           |
| `api not found: <api>`                                          | `args.api` doesn't match the title of a loaded specification.                                      |
| `ambiguous webhook '<name>': use args.api to refine`            | Several specifications define the webhook and `api` is not set.                                    |
| `multiple operations specified: use args.method to refine`      | The webhook has more than one operation and `method` is not set.                                   |
| `required <in> parameter <name> not found`                      | A required query, cookie or header parameter is missing, for example `required query parameter event not found`. |
| `failed to parse <in> parameter <name>: ...`                    | The value doesn't match the schema of the parameter.                                               |
| `request body is required`                                      | The webhook requires a request body and neither `data` nor `body` is set.                          |
| `multiple request body contents specified: use args.headers to refine` | The specification defines several request body contents and `headers` has no `Content-Type`. |
| `no response for '<status>' specified`                          | The receiver answered with a status code that the webhook doesn't define as a response.            |
| `content type '<type>' for '<status>' not specified`            | The response body has a content type that the specification doesn't define for this status code.   |

## Examples

```javascript
import { app, webhook } from 'mokapi'

export default function() {
    app.http().post('/pets', (request, response) => {
        const result = webhook('newPet', 'http://localhost:8080/hooks', {
            query: { event: 'created' },
            cookies: { session: 'abc' },
            headers: { 'X-Signature': 'sig' },
            data: { id: 1 }
        })
        response.data = { webhookStatus: result.statusCode }
    })
}
```

If two specifications define a webhook with the same name, select one with `api`. The value is the `info.title`
of the specification.

```javascript
import { webhook } from 'mokapi'

export default function() {
    const result = webhook('newPet', 'http://localhost:8080/hooks', {
        api: 'Petstore',
        data: { id: 1 },
        timeout: '5s'
    })
    console.log(result.statusCode)
}
```

## Dashboard

The request appears in the [Timeline](/docs/get-started/dashboard.md#timeline) with the badge `HTTP→`, as an effect of the event whose handler or job sent it.
