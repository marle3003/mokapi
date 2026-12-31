---
title: HTTP PATCH Request – patch( url, [body], [args] )
description: Use Mokapi's JavaScript API to mock HTTP PATCH requests. Customize responses, handle request data, and simulate APIs for testing and development.
---
# patch( url, [body], [args] )

Make a PATCH request

The function waits for the answer. It can also call the API of Mokapi itself, see
[Calls to your own API](/docs/javascript-api/mokapi-http/args.md#calls-to-your-own-api). In an `async` handler, use
[`fetch()`](/docs/javascript-api/mokapi-http/fetch.md) instead.

| Parameter       | Type   | Description                                                                                      |
|-----------------|--------|--------------------------------------------------------------------------------------------------|
| url             | string | Request URL like https://foo.bar                                                                 |
| body (optional) | any    | Request body, objects will be encoded as application/json. If missing, `undefined` or `null`, the request is sent without a body. The string `'null'` sends the JSON value null. |
| args (optional) | object | [Args](/docs/javascript-api/mokapi-http/args.md) object containing additional request parameters |

## Returns

| Type     | Description                                                         |
|----------|---------------------------------------------------------------------|
| Response | [Response](/docs/javascript-api/mokapi-http/httpresponse.md) object |

## Example

```javascript
import { patch } from 'mokapi/http'

export default function() {
    patch("https://foo.bar/foo")
}
```

## Dashboard

Mokapi records the request and shows it in the [Timeline](/docs/get-started/dashboard.md#timeline) with the badge `HTTP→`, as an effect of the event whose handler or job sent it.
