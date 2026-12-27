---
title: Fetch – fetch( url, [opts] )
description: Use Mokapi's JavaScript API to send HTTP requests. Customize methods, headers, timeouts, and request data for testing and development.
---
# fetch( url, [opts] )

The `fetch()` function provides a Promise-based interface for making HTTP requests in Mokapi’s JavaScript environment.
It works similarly to the browser’s Fetch API.

`fetch()` reads the URL and options when you call it, so changing the options object or body afterwards doesn't
affect the request. Invalid options, such as a `method` that is not a string, throw an error at the call.
Request errors and timeouts reject the promise.

Unlike [`get()`](/docs/javascript-api/mokapi-http/get.md) and the other synchronous functions, `fetch()` doesn't block
the script. Use it in an `async` handler to call your own API, especially if the called handler uses `await`. See
[Calls to your own API](/docs/javascript-api/mokapi-http/args.md#calls-to-your-own-api).

| Parameter       | Type   | Description                                                                                                      |
|-----------------|--------|------------------------------------------------------------------------------------------------------------------|
| url             | string | Request URL e.g. https://foo.bar                                                                                 |
| opts (optional) | object | [FetchOptions](/docs/javascript-api/mokapi-http/fetchoptions.md) object containing additional request parameters |

## Returns

| Type              | Description                                                                                      |
|-------------------|--------------------------------------------------------------------------------------------------|
| Promise<Response> | A promise that resolves to a [Response](/docs/javascript-api/mokapi-http/httpresponse.md) object |

## Example

```javascript
import { fetch } from 'mokapi/http'

export default async function() {
    const res = await fetch('https://foo.bar/foo', {
        method: 'PUT',
        body: { 'foo': 'bar' },
        headers: { 'Content-Type': 'application/json' }
    })
    console.log(res.json())
}
```

## Dashboard

Mokapi records the request and shows it in the [Timeline](/docs/get-started/dashboard.md#timeline) with the badge `HTTP→`, as an effect of the event whose handler or job sent it.
