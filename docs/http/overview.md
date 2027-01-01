---
title: How to mock HTTP APIs with Mokapi
description: Mock any HTTP API from an OpenAPI specification with Mokapi. Get realistic responses, request validation and scripting for your own logic in minutes.
---

# Mocking HTTP APIs

## Quick Start: Mock an API in seconds

Run this single command to start mocking Swagger's PetStore API:

```bash
mokapi https://petstore3.swagger.io/api/v3/openapi.json
```

Open your browser and navigate to `http://localhost/api/v3/pet/12`. You'll see a generated response like:

```json
{
  "id": 12,
  "name": "Bruiser",
  "category": {
    "id": 1,
    "name": "Dogs"
  },
  "photoUrls": ["https://example.com/photo1.jpg"],
  "status": "available"
}
```

That's it! Mokapi automatically generates realistic data based on your OpenAPI specification.

## What You'll Learn

By the end of this guide, you'll know how to:
- Launch a mock HTTP API using an OpenAPI specification
- Customize responses with Mokapi Scripts
- Work with OpenAPI 3.0, 3.1 and 3.2 (any patch version) and Swagger 2.0 specifications
- Simulate different API scenarios for testing

## Prerequisites

Before you start, make sure you have:

- Mokapi installed on your system ([installation guide](/docs/get-started/installation.md))
- An OpenAPI (3.0, 3.1 or 3.2) or Swagger 2.0 specification file (or URL)
- For custom scripts, basic TypeScript or JavaScript knowledge

## Basic Usage

### Using a Remote Specification

Point Mokapi to any publicly accessible OpenAPI specification:

```bash
mokapi https://petstore3.swagger.io/api/v3/openapi.json
```
```text box=tip
Mokapi supports both simplified syntax (`mokapi <url>`) and
verbose flags (`mokapi --providers-http-url <url>`). This guide uses the
simplified syntax for clarity.
```

**What happens:**
1. Mokapi downloads the specification
2. Starts the HTTP server on hosts and ports defined in `servers` specification (default port: 80)
3. Creates HTTP endpoints for all defined paths
4. Generates responses matching your schema definitions
5. Starts a dashboard server on `http://localhost` (default port: 8080)

The dashboard shows all available endpoints, recent requests, and response statistics.
The API server and dashboard run independently and can use different ports.

**Try it:**
```bash
curl http://localhost/api/v3/pet/12
```

### Using a Local Specification File

```bash
mokapi /path/to/your/openapi.yaml
```

This works with both `.json` and `.yaml` files.

### Behind a Proxy?

If you need to fetch specifications through a proxy server:

```bash
mokapi --providers-http-proxy http://proxy.server.com:8080 -- https://petstore3.swagger.io/api/v3/openapi.json
```

## Customizing Responses with Mokapi Scripts

A Mokapi Script changes the response that Mokapi generates, returns an error or delays an answer. This script
returns a specific pet for ID 12. Every other ID still gets generated data:

```javascript tab=petstore.js
import { app } from 'mokapi'

export default function() {
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 12) {
            response.data = {
                id: 12,
                name: 'Garfield',
                category: { id: 3, name: 'Cats' },
                photoUrls: [],
                status: 'available'
            }
        }
    })
}
```

```bash
mokapi https://petstore3.swagger.io/api/v3/openapi.json petstore.js
curl http://localhost/api/v3/pet/12
```

See [Scripting HTTP with Mokapi](/docs/http/scripting.md) for specific responses, partly changed responses,
errors, delays, state across requests and shared logic for all endpoints. To read credentials from `security`
schemes (Basic, Bearer, API keys) or to return `401` for invalid ones, see
[Mocking OpenAPI Security Schemes](/docs/http/security.md).

## Understanding Request Matching

When writing Mokapi Scripts, you'll often need to identify which API endpoint was called.

With `app.http()`, the path template of your OpenAPI specification does the matching. A handler
registered with `get('/pet/{petId}', ...)` runs only for `GET` requests to that path, whatever the
server base path is. Path parameters are in `request.path`:

```javascript
import { app } from 'mokapi'

// OpenAPI spec defines: /pet/{petId}
// User requests: http://localhost/api/v3/pet/12

export default function() {
    app.http().get('/pet/{petId}', (request, response) => {
        console.log(request.path.petId)  // 12
        console.log(request.url.path)    // "/api/v3/pet/12"
    })
}
```

If you use `on('http')` instead, the handler runs for every request and you decide in the handler
whether it applies.

### Using `request.key`

In an `on('http')` handler, `request.key` contains the path pattern from your OpenAPI specification:

```javascript
import { on } from 'mokapi'

// OpenAPI spec defines: /pet/{petId}
// User requests: http://localhost/api/v3/pet/12

export default function() {
    on('http', (request, response) => {
        console.log(request.key)         // "/pet/{petId}"
        console.log(request.operationId) // "getPetById" defined in OpenAPI spec
        console.log(request.url.path)    // "/api/v3/pet/12"
    })
}
```

Compare `request.key` to match the correct endpoint, not the URL path:

```javascript
// Reliable: matches the OpenAPI path pattern
if (request.key === '/pet/{petId}') {
    // Your logic here
}

// Fragile: breaks if the base path changes
if (request.url.path.startsWith('/api/v3/pet/')) {
    // Your logic here
}
```

## Invalid requests

If a request doesn't match the specification, Mokapi answers with `500 Internal Server Error`. It never
uses a 4xx status for this, because your specification can define its own `400` or `415` response. A 4xx
from Mokapi's own validation would look like that response, and a test could mistake it for an intended
scenario.

| Mismatch                                              | Status |
|-------------------------------------------------------|--------|
| Invalid path, query, header or cookie parameter       | 500    |
| Invalid request body                                  | 500    |
| `Content-Type` the operation doesn't accept           | 500    |
| `Accept` that matches none of the response contents   | 500    |

A request without a body is only invalid if the operation has `required: true` in its `requestBody`. The default is
`false`. Without a body, Mokapi doesn't check the `Content-Type` of an optional request body.

A request that matches no path still answers `404 Not Found`. A path that doesn't define the request
method answers `405 Method Not Allowed` with an `Allow` header. Neither depends on a response of your
specification, so they can't collide with one.

The reason is in the response body as `text/plain`:

```bash
curl -i http://localhost/pet/abc
```

```
HTTP/1.1 500 Internal Server Error
Content-Type: text/plain; charset=utf-8

Param "petId": 1 validation error:
	- /: invalid type, expected integer but got string (type)
```

A schema error has one line per violation: a [JSON Pointer](https://www.rfc-editor.org/rfc/rfc6901) to the
value, the message and the violated schema keyword in parentheses. `/` stands for the whole document, or for
the whole value of a parameter. A `POST /pet` with a number in `photoUrls` answers:

```
read request body 'application/json' failed: 1 validation error:
	- /photoUrls/0: invalid type, expected string but got number (type)
```

For `required`, the pointer names the object that lacks the property. For a property that isn't allowed, it
names the property itself. The reasons of `oneOf`, `anyOf` and `allOf` are indented below their line. The
text contains at most 20 violations per level and then ends with a line such as `... and 4980 more`.

Mokapi checks all parameters before it answers, so several invalid ones are reported together, each with its
own block:

```
Parse query parameter 'status' failed: 1 validation error:
	- /: value 'lost' does not match one in the enumeration [available, pending, sold] (enum)
parse query parameter 'limit' failed: 1 validation error:
	- /: invalid type, expected integer but got string (type)
```

The body is only checked if all parameters are valid.

The [dashboard](/docs/http/dashboard.md) lists the violations in the tab **Errors** of the request, and the
trace marks the Request step as failed. Mokapi logs an invalid request at `INFO`, because it comes from the
client. `ERROR` is reserved for problems in the mock itself, such as a missing response definition or a
script that throws.

## Working with Swagger 2.0

Mokapi fully supports Swagger 2.0 specifications. When you provide a Swagger 2.0 file,
Mokapi automatically converts it to OpenAPI 3.0 internally.

### Schema Reference Translation

**Swagger 2.0:**
```yaml
definitions:
  Pet:
    type: object
```

**OpenAPI 3.0 (how Mokapi sees it):**
```yaml
components:
  schemas:
    Pet:
      type: object
```

Mokapi handles this translation automatically - you don't need to modify your specs.

### What This Means for You

✅ Your Swagger 2.0 specs work immediately - no conversion needed  
✅ Reference resolution handled automatically - Mokapi translates between formats  
✅ Schema paths differ - Mokapi transforms the path

## Next Steps

- [Scripting HTTP with Mokapi](/docs/http/scripting.md): Specific responses, errors, delays, state and middleware.
- [Mocking the Petstore REST API](/docs/http/quick-start.md): A guided example with the dashboard.
- [Mocking OpenAPI Security Schemes](/docs/http/security.md): Read credentials and return `401`.
