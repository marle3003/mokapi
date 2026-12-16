---
title: Mokapi behind Reverse Proxy
description: Run Mokapi behind a reverse proxy and set CORS headers on every HTTP response with a Mokapi script, so browser apps can call your mocked API.
icon: bi-diagram-3-fill
tech: core
related:
  - /docs/configuration/use-cases/reverse-proxy
---

# Mokapi behind Reverse Proxy

Example how to use Mokapi behind a reverse proxy by setting CORS header for each HTTP response

```javascript tab=cors.js  
import { on } from 'mokapi'

export default function () {
    on('http', function (request, response) {
        response.headers["access-control-allow-origin"] = "*"
        return true
    })
}
```