---
title: Args Object | Mokapi HTTP Module Function Parameters
description: The Args object is used by functions in the Mokapi HTTP module to access request parameters, headers, body data, and more for API mocking logic.
---
# Args

Args is an object used by functions in the module mokapi/http 
and contains request-specific arguments like HTTP headers.

| Name         | Type           | Description                                                                                          |
|--------------|----------------|------------------------------------------------------------------------------------------------------|
| headers      | object         | Key-value pair object                                                                                |
| maxRedirects | number         | The number of redirects to follow. Default value is 5. A value of 0 (zero) prevents all redirection. |
| timeout      | number, string | Maximum time to wait for the request to complete. Default timeout is 60 seconds ("60s"). A number is interpreted as milliseconds. A value of 0 (zero) means no timeout. |
| insecure     | boolean        | If set to true, TLS certificate verification is skipped. Default is false.                           |

Options you leave out, or set to `undefined` or `null`, keep their defaults. This also applies to `timeout`: passing
only `headers` still gives the 60 second timeout.

When Mokapi stops following redirects because of `maxRedirects`, the function returns the last redirect response
(for example status `302`) and no error.

## Example of Accept header

```javascript
import { get } from 'mokapi/http'

export default function() {
    const res = get('https://foo.bar', {
        headers: {Accept: 'application/json'}
    })
    console.log(res.json())
}
```

## Example max redirects

```javascript
import { get } from 'mokapi/http'

export default function() {
    const res = get('https://foo.bar', {
        maxRedirects: 0
    })
    console.log(res.headers['Location'][0])
}
```

## Example timeout

```javascript
import { get } from 'mokapi/http'

export default function() {
    const res = get('https://foo.bar', {
        timeout: '10s'
    })
}
```

## Example no timeout

A timeout of 0 (zero) turns the timeout off. The call waits until the server has answered, so use it only if you
control how long the server takes.

```javascript
import { get } from 'mokapi/http'

export default function() {
    const res = get('https://foo.bar/slow', {
        timeout: 0
    })
}
```

## Waiting for the answer

`get()`, `post()`, `put()`, `patch()`, `delete()`, `head()` and `options()` are synchronous. The script waits until
the answer is there or the timeout is reached, and returns the response. While it waits, timers and requests to other
handlers of the script wait too. Use [`fetch()`](/docs/javascript-api/mokapi-http/fetch.md) in an `async` handler if
the script should keep working meanwhile.

## Calls to your own API

A script can call the API that Mokapi itself serves. Mokapi answers the call, also if a handler of the same script
handles the path. While the script waits for the answer, it runs the handlers that this call needs. Timers and
other requests to the script still wait until the call is done.

```javascript
import { app } from 'mokapi'
import { get } from 'mokapi/http'

export default function() {
    app.http().get('/outer', (request, response) => {
        const inner = get('http://localhost:8080/inner')
        response.data = { inner: inner.json() }
    })
    app.http().get('/inner', (request, response) => {
        response.data = { name: 'inner' }
    })
}
```

Two cases end the call with an error. The error is thrown as a string, like other errors of this module:

| Case | Error |
|------|-------|
| The called handler uses `await` and has not finished when it returns. The script can't run the rest of it while it waits. The called handler finishes afterwards. | `GET http://localhost:8080/inner: a handler of this script uses await and can't finish while the script waits for the answer. Use await fetch(...) in an async handler` |
| Scripts call each other more than 20 times in a row, for example `/outer` calls `/outer`. | `GET http://localhost:8080/outer: scripts call each other more than 20 times in a row` |

To call a handler that uses `await`, make the calling handler `async` and use `fetch()`:

```javascript
import { app } from 'mokapi'
import { fetch } from 'mokapi/http'

export default function() {
    app.http().get('/outer', async (request, response) => {
        const inner = await fetch('http://localhost:8080/inner')
        response.data = { inner: inner.json() }
    })
}
```

Mokapi recognizes a call to its own API by the connection of the request. A request that goes through a proxy or a
port mapping isn't recognized, so it waits for the answer until the timeout.
