---
title: FetchOptions | Mokapi HTTP Module Function Parameters
description: The FetchOptions object defines parameters for the fetch() function in Mokapi's HTTP module, including method, headers, body, timeout, and redirect settings.
---
# FetchOptions

The `FetchOptions` object defines additional parameters for the [`fetch()`](/docs/javascript-api/mokapi-http/fetch.md) function in the `mokapi/http` module.  
It allows you to customize request behavior such as HTTP method, headers, body, timeout, and redirect handling.

| Name         | Type           | Description                                                                                                                                              |
|--------------|----------------|----------------------------------------------------------------------------------------------------------------------------------------------------------|
| method       | string         | The HTTP method used for the request (e.g. `"GET"`, `"POST"`, `"PUT"`). Defaults to `"GET"`.                                                             |
| body         | any            | The request body to send. A string is sent as is. Any other value is serialized to JSON if `Content-Type` is not set or is a JSON type (`application/json`, `application/problem+json`). With any other `Content-Type`, the promise is rejected, so pass a string. Mokapi does not add the `Content-Type` header itself. If missing, `undefined` or `null`, the request is sent without a body. The string `'null'` sends the JSON value null. |
| headers      | object         | Key-value pairs representing HTTP headers to include with the request.                                                                                   |
| maxRedirects | number         | The number of redirects to follow. Default value is 5. A value of 0 (zero) prevents all redirection. Mokapi then returns the redirect response. |
| timeout      | number, string | Maximum time to wait for the request to complete. Default timeout is 60 seconds ("60s"), also if you set other options. A number is interpreted as milliseconds. A value of 0 (zero) means no timeout. |
| insecure     | boolean        | If set to true, TLS certificate verification is skipped. This allows connections to servers with self-signed or invalid certificates. Default is false.  |

## Example of Accept header

```javascript
import { fetch } from 'mokapi/http'

export default async function() {
    const res = await fetch('https://foo.bar', {
        headers: {Accept: 'application/json'}
    })
    console.log(res.json())
}
```

## Send a PUT request with a JSON body

```javascript
import { fetch } from 'mokapi/http'

export default async function() {
    const res = await fetch('https://foo.bar', {
        method: 'PUT',
        body: { foo: 'bar' },
        headers: { 'Content-Type': 'application/json' }
    })
    console.log(res.json())
}
```
