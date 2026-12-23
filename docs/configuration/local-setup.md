---
title: Local Setup and Defaults
description: What Mokapi needs to run, which ports and network interfaces it uses, what is on by default and unprotected, and how to turn it off on shared machines.
---
# Local Setup and Defaults

## Requirements

Mokapi is a single Go binary without runtime dependencies. You don't need a JVM, a database or any other
service. Install it with Homebrew, Chocolatey, a binary download, Docker (`mokapi/mokapi`) or npm
(`go-mokapi`). The npm package ships the binary for your platform, but Node.js is needed to install it and to
start Mokapi through `mokapi` or `npx go-mokapi`. See [Install Mokapi](/docs/get-started/installation.md) for
all options.

## Ports

Mokapi doesn't use one port for everything. The dashboard and the mocks listen on different ports,
depending on what you configure:

| Port | What listens there | Source of the port |
|------|--------------------|--------------------|
| 8080 | Dashboard, REST API, [health check](/docs/configuration/health-check) and MCP server | [`--api-port`](/docs/configuration/static/cli-flags#api-port), [`--health-port`](/docs/configuration/static/cli-flags#health-port), [`--mcp-server-port`](/docs/configuration/static/cli-flags#mcp-server-port) |
| 80 / 443 | HTTP / HTTPS mocks whose server URL has no port, and OpenAPI specs without `servers` (port 80) | `servers` of the OpenAPI spec |
| 80 | WebSocket mocks whose host has no port, and AsyncAPI specs for WebSocket without `servers` | `servers` of the AsyncAPI spec |
| 9092 | Kafka brokers whose host has no port | `servers` of the AsyncAPI spec |
| 1883 | MQTT brokers whose host has no port | `servers` of the AsyncAPI spec |
| 25, 465, 143, 993 | SMTP, SMTPS, IMAP and IMAPS servers whose host has no port | `servers.<name>.host` of the [mail](/docs/mail/overview.md) config |
| none | LDAP: the port is part of `host`, for example `:389`, and `host` is required | `host` of the [LDAP](/docs/ldap/overview.md) config |
| any | Any port that a spec defines, for example `8081` for `http://localhost:8081` | `servers` of the spec |

If an HTTP mock uses the same port as the dashboard, for example 8080, both share one server. The same
applies to the health check and the MCP server when you move them to a port that an HTTP mock uses.

## Network interfaces

Mokapi binds every server to all network interfaces (`:<port>`), not only to localhost. This applies to the
dashboard, the REST API, the health check, the MCP server and the HTTP, Kafka, MQTT, WebSocket, SMTP and IMAP
mocks. There is no option to change it.

The host in the `servers` of an OpenAPI spec only decides how Mokapi routes a request to a spec. A spec with
`http://localhost:8081` still listens on all interfaces. The host of a Kafka broker is only part of the metadata
that it sends to clients.

LDAP is the exception. Mokapi uses `host` as written, so `host: 127.0.0.1:389` binds only to localhost, see
[LDAP](/docs/ldap/overview.md).

Everything else needs another layer:

- Block the ports with the firewall of your machine or network.
- In Docker, publish only to the loopback interface of the host: `-p 127.0.0.1:8080:8080`. See
  [Docker and Docker Compose](/docs/configuration/use-cases/docker.md).

## What is on by default

| Interface | Default | Port and path | Authentication | Turn off with |
|-----------|---------|---------------|----------------|---------------|
| [Dashboard](/docs/configuration/dashboard.md) | on | 8080, `/dashboard` | none | [`--api-dashboard=false`](/docs/configuration/static/cli-flags#api-dashboard) |
| [REST API](/docs/configuration/dashboard-api.md) | on | 8080, `/api` | none | cannot be turned off |
| [Health check](/docs/configuration/health-check) | on | 8080, `/health` | none | [`--health-enabled=false`](/docs/configuration/static/cli-flags#health-enabled) |
| [MCP server](/docs/configuration/use-cases/mcp-server.md) | on | 8080, `/mcp` | none | [`--mcp-server-enabled=false`](/docs/configuration/static/cli-flags#mcp-server-enabled) |
| [Script playground](#script-playground) | off | 8080, `/api/playground` | none | enabled with [`--api-playground`](/docs/configuration/static/cli-flags#api-playground) |

`--api-dashboard=false` removes only the web UI. The REST API keeps running, because Mokapi always starts
it. You can move it with `--api-port` and `--api-path`, but not switch it off.

None of these interfaces checks credentials. By default the REST API answers with
`Access-Control-Allow-Origin: *`, so a web page opened in any browser on your machine can read from it,
including the contents of your configuration files. It can also write, for example produce Kafka messages or set
an [override](/docs/http/dashboard.md#override-an-operation) that changes the responses of an HTTP operation. If
the health check or the MCP server share the port of the REST API, they get the same CORS header.

[`--api-cors-origins`](/docs/configuration/static/cli-flags#api-cors-origins) restricts this. It defaults to
`*`, so nothing changes until you set it. With a list of origins, Mokapi answers a request with any other
`Origin` header with `403` before it runs, also a preflight request, for the dashboard, the REST API and for
the health check and MCP server on the same port. A request from the dashboard itself (same origin) and a
request without an `Origin` header, such as curl, a script or the health check of an orchestrator, still pass.

```bash
mokapi --api-cors-origins http://localhost:6006
```

Entries are compared case-insensitively. Leave out default ports, because browsers don't send them.
Behind a reverse proxy that rewrites the `Host` header or terminates TLS, the dashboard no longer looks like
the same origin, so add its origin to the list, see
[Dashboard behind a reverse proxy](/docs/configuration/use-cases/reverse-proxy.md#cors-and-the-dashboard-origin).

## Script playground

The playground lets you write and run scripts in the dashboard. It is off by default. Turn it on with
[`--api-playground`](/docs/configuration/static/cli-flags#api-playground):

```bash
mokapi --api-playground
```

A script from the playground runs with the rights of the Mokapi process, like a script file you load
yourself. It can read files, call other hosts and, on a cloud instance, use the credentials of the instance's
IAM role. Mokapi listens on all network interfaces and the API needs no authentication, so enable the
playground only on a machine where you trust everyone who can reach port 8080.

The playground doesn't accept `*` in `api.cors.origins`, because any web page in your browser could otherwise
send code to Mokapi. A request is accepted only if both checks pass:

- It has no `Origin` header (curl, a script), the `Origin` of the API server itself, or an origin that you list
  explicitly in `api.cors.origins`.
- Its `Host` header is `localhost`, a loopback address such as `127.0.0.1` or `[::1]`, or the host of a listed
  origin. This stops DNS rebinding, where a foreign page makes your browser treat the address of Mokapi as its own.

Every other request answers `403`. If you open the dashboard through a LAN address such as
`http://192.168.1.5:8080`, add that origin to the list, even if the list contains `*`:

```yaml
api:
  playground: true
  cors:
    origins:
      - http://192.168.1.5:8080
```

## Changes while running

Mokapi reloads dynamic configuration without a restart. The file provider reacts to file system changes,
the HTTP provider and the Git provider check for updates every 3 minutes by default, and the npm provider
watches the directory of an installed package. See [Dynamic Configuration](/docs/configuration/dynamic/overview.md).
The static configuration (flags, environment variables and config file) is read once at startup, so changing a
port or turning the dashboard off needs a restart.

## Controlling responses

Mokapi answers with examples from your spec, or with generated data that matches the schema. The default
status code is the first 2xx response of the operation. To decide the response yourself, write a
[script](/docs/javascript-api/overview.md) with `on('http', ...)`. You can't pick an example or a status
code per request with a header or a query parameter. The [REST API](/docs/configuration/dashboard-api.md) lets
you check a request and its response against your contracts.

To change the status code or the delay of one HTTP operation while Mokapi runs, set an
[override](/docs/http/dashboard.md#override-an-operation) in the dashboard or with the
[REST API](/docs/configuration/dashboard-api.md#override-an-operation). It applies to every request of that
operation until you remove it or restart Mokapi. Like the rest of the REST API, it needs no authentication.

## Shared machines and CI

Treat the defaults as meant for a developer machine. On a shared host, a build agent or a server:

- Turn off what you don't use: `--mcp-server-enabled=false`, `--health-enabled=false` (keep it if
  your orchestrator needs it) and `--api-dashboard=false`.
- Don't publish or expose port 8080. The REST API stays reachable on it, even without the dashboard.
- Block the other mock ports with the firewall if only local tests use them.
- Leave `--api-playground` off. It runs code with the rights of the Mokapi process.
- Set `--api-cors-origins` to the origins you trust, for example `http://localhost:6006`. Without it, a browser
  can call the REST API of a Mokapi on `localhost` from any web page because of the CORS header.

The origin check is no replacement for the firewall. A request without an `Origin` header always passes, and a
page can still send one that the browser treats as the same origin (DNS rebinding). Not publishing the port and
a firewall still matter.

## Next steps

- [Running Mokapi](/docs/configuration/running-mokapi.md): the commands you use most
- [CLI Flags](/docs/configuration/static/cli-flags): every flag with its default
- [Docker and Docker Compose](/docs/configuration/use-cases/docker.md): publish ports and mount specs
- [MCP Server](/docs/configuration/use-cases/mcp-server.md): what the MCP server can do and its security notes
