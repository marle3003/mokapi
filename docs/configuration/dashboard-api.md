---
title: Dashboard API
description: The REST API behind the Mokapi dashboard, with endpoints that validate an HTTP request and response or a WebSocket message against your contracts.
---
# Dashboard API

The dashboard reads its data from an API on the same port, under `/api`. Most endpoints exist
for the dashboard and may change between releases. These are useful on their own, for example in
a test or a script. To change the port or the path prefix, see
[Dashboard Configuration](/docs/configuration/dashboard.md).

The API has no authentication and by default answers with `Access-Control-Allow-Origin: *`. You can't turn it
off, but you can restrict the origins that may call it, see [CORS](#cors) and
[Local Setup and Defaults](/docs/configuration/local-setup.md#what-is-on-by-default).

The endpoints:

| Path                              | Description                                               |
|-----------------------------------|-----------------------------------------------------------|
| GET /api/info                     | Version and build time of Mokapi, the active protocols    |
| GET /api/services                 | All services with their protocol                          |
| GET /api/events                   | Recorded events, newest first by default, in pages (`page`, `size`, `order`), see [Filter events](#filter-events) and [Failed events](#failed-events) |
| GET /api/events/{id}              | One event                                                 |
| GET /api/jobs                     | Scheduled jobs                                            |
| GET /api/configs                  | The files that Mokapi uses, with load errors, see [Configs](#configs) |
| GET /api/configs/{id}             | One file                                                  |
| GET /api/configs/{id}/data        | The content of a file                                     |
| GET /api/system/memory            | Memory of Mokapi and the estimated size of the event stores, see [System memory](#system-memory) |
| GET /api/system/config            | How Mokapi was started: config file, values with their source, secrets masked, see [Startup configuration](#startup-configuration) |
| GET /api/search/query?q=...       | Full-text search, see [Search](#search). The dashboard uses it for its [Search tab](/docs/get-started/dashboard.md#search) |
| GET /api/services/ldap/{service}/entry?dn=... | One entry of an LDAP directory, see [LDAP entry](#ldap-entry) |
| POST /api/services/http/validate  | Validate an HTTP request and response, see below          |
| POST /api/services/websocket/validate | Validate a WebSocket message, see [Validate a WebSocket message](#validate-a-websocket-message) |
| GET /api/services/http/{api}/override | The override of an HTTP operation, see [Override an operation](#override-an-operation) |
| PUT /api/services/http/{api}/override | Set the override of an HTTP operation                     |
| DELETE /api/services/http/{api}/override | Remove the override of an HTTP operation               |

The dashboard also uses `/api/playground/...` endpoints to run scripts. They are internal, not part of the
documented API and may change without notice. They answer `403` unless you turn on
[`--api-playground`](/docs/configuration/static/cli-flags#api-playground), and even then they ignore `*` in
`api.cors.origins`, see [Local Setup and Defaults](/docs/configuration/local-setup.md#script-playground).

## Filter events

`GET /api/events` takes filters in the form `traits[name]` and `http[method]`. An event has to match all of
them. To select several APIs, repeat `traits[name]`: one of the names has to match.

A comma is part of the value in `traits[...]`, `http[url]`, `http[requestHeader]` and `http[responseHeader]`.
If you repeat a header filter, all headers have to match.

`http[method]`, `http[statusCode]` and `http[clientIP]` accept comma-separated lists. For status code and
client IP, an event has to match one of the entries without `!` (if there are any) and none of the entries
with `!`.

This returns the requests of two APIs with a 2xx status other than 201. `-g` stops curl from reading the
brackets as a pattern:

```bash
curl -g 'http://localhost:8080/api/events?traits[namespace]=http&traits[name]=Petstore&traits[name]=Orders&http[statusCode]=2xx,!201'
```

### Runs of one job

Every run of a job is an event with `traits[namespace]=job`. The trait `jobId` holds the `id` of the job in
`GET /api/jobs`, so it tells two jobs with the same name apart. Mokapi keeps the latest runs of each job in
a store of its own, 100 by default, see
[`--event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size). A frequent job
doesn't push out the runs of another job.

Take the id from the job list, then ask for its runs:

```bash
curl -s http://localhost:8080/api/jobs
curl -g 'http://localhost:8080/api/events?traits[namespace]=job&traits[jobId]=<id>'
```

The answer is the page of events with `items` and `total`. The `data` of a run has the schedule, the number of the
run, its duration in milliseconds, the logs and the `error` if the handler threw one. Add `failed=true` to get only the runs
that failed, see [Failed events](#failed-events). The id changes if the order of the jobs in the script changes, so read
it again after you reload a script.

## Failed events

An event that Mokapi rejected, or that failed in Mokapi, in a script or on the way to a receiver, has
the field `failure`. `GET /api/events` and `GET /api/events/{id}` both return it, and it's omitted for
all other events. A status that a script or an example returns on purpose is no failure, see
[What counts as a problem](/docs/get-started/dashboard.md#what-counts-as-a-problem).

A request for a path that the specification doesn't define looks like this, with `data` shortened:

```json
{
  "id": "6affa2a3-5361-4a98-bfdf-4982ed96f35f",
  "traits": { "name": "Petstore", "namespace": "http", "type": "request" },
  "time": "2026-12-24T10:34:49.357789+01:00",
  "data": { "...": "..." },
  "failure": {
    "status": "404 Not Found",
    "reason": "no matching endpoint found: GET http://localhost:18765/orders"
  }
}
```

`reason` is the error text and can have several lines. `status` depends on the event:

| Event                                             | `status`                                        |
|---------------------------------------------------|-------------------------------------------------|
| HTTP request that Mokapi answers with its own error | The status sent, for example `404 Not Found`  |
| Outgoing HTTP request or webhook without response | `Not delivered`                                 |
| Webhook response that doesn't match the specification | The status received                         |
| Kafka or MQTT message, MQTT connection, mail      | `Rejected`                                      |
| WebSocket message                                 | `Invalid message`                               |
| LDAP request                                      | The LDAP status, or `Status <code>` for a code without a name |
| Job run                                           | `Error`                                         |
| Failed event handler                              | `Script error`                                  |

If Mokapi rejected an event and its handler failed as well, `failure` describes the rejection.

`failed=true` returns only failed events, `failed=false` only the others. Any other value returns
`400` with `{ "message": "invalid query parameter 'failed'" }`. Mokapi filters before paging, so
`total` is the number of matching events. You can combine it with `traits`, `page`, `size` and
[`order`](#stream-messages). This returns the 10 oldest failed requests of one API that Mokapi still
keeps:

```bash
curl -g "http://localhost:8080/api/events?traits[namespace]=http&traits[name]=Petstore&failed=true&order=oldest&page=1&size=10"
```

### Validation errors

If an event failed because data doesn't match its schema, `data` has `validationErrors` with one entry per
violation:

```json
{
  "validationErrors": [
    {
      "location": "request.body",
      "path": "/photoUrls/0",
      "keyword": "type",
      "message": "invalid type, expected string but got number"
    }
  ]
}
```

| Field      | Description                                                                                          |
|------------|------------------------------------------------------------------------------------------------------|
| location   | The checked part. HTTP: `request.body`, `response.body` or a parameter such as `request.query.limit`. Kafka: `message.key` or `message.header.<name>`, missing for the value. MQTT and WebSocket have none. |
| path       | JSON pointer into the data, `""` for the whole of it. Missing for an error without a position, such as malformed JSON. |
| keyword    | The violated schema keyword, missing for errors that aren't from a keyword                           |
| message    | What is wrong                                                                                        |
| errors     | The reasons of `oneOf`, `anyOf` or `allOf`, in the same format without `location`                    |
| errorCount | The full number of reasons, only if `errors` was cut                                                 |

Mokapi keeps at most 20 violations per level. If it cut the list, `validationErrorCount` has the full number.
For a WebSocket message, `validationErrors` is an object with a list per message id, and
`validationErrorCount` an object with the number for each id whose list was cut:

```json
{
  "validationErrors": {
    "ChatMessage": [
      { "path": "", "keyword": "required", "message": "required properties are missing: text" }
    ]
  }
}
```

## Search

`GET /api/search/query` searches what your services define, your configuration files and the events
Mokapi recorded. It is the endpoint behind the [Search](/docs/get-started/dashboard.md#search) of the
dashboard. Mokapi answers with `400` if you turned search off with
[`--api-search-enabled`](/docs/configuration/static/cli-flags#api-search-enabled).

| Parameter | Description                                                                              |
|-----------|------------------------------------------------------------------------------------------|
| q         | The text. Words are combined with OR. `+word` is required, `-word` excluded, `"two words"` is a phrase, `word*` the start of a word, and `field:value` searches one field, for example `+statusCode:>=400`. An empty text finds everything. A word that starts with `http://` or `https://` is searched as text. |
| group     | `recorded` (events), `defined` (services, paths, operations, topics, channels, mailboxes and LDAP entries) or `files` (configuration files). Without it, all groups |
| protocol  | `http`, `kafka`, `mqtt`, `websocket`, `ldap` or `mail`: only the definitions and events of that protocol. Another value finds nothing |
| limit     | Results per page, default 10                                                             |
| index     | Page number, starting at 0, default 0                                                    |

This returns the first 20 recorded HTTP events with a status of 400 or higher. `--data-urlencode` takes care of
the `+` and the `>=`:

```bash
curl -G 'http://localhost:8080/api/search/query' --data-urlencode 'q=+statusCode:>=400' \
  -d group=recorded -d protocol=http -d limit=20
```

The answer has the results of the page, the number of all results in `total` and the `facets`:

```json
{
  "results": [
    {
      "type": "Event",
      "domain": "Swagger Petstore",
      "title": "http://localhost/v2/user/login?username=ajohnson",
      "params": { "type": "event", "id": "6affa2a3-5361-4a98-bfdf-4982ed96f35f", "traits.namespace": "http" },
      "time": "2026-12-26T20:49:00Z",
      "event": { "id": "6affa2a3-5361-4a98-bfdf-4982ed96f35f", "...": "..." }
    }
  ],
  "facets": {
    "group": [
      { "value": "recorded", "count": 3 },
      { "value": "defined", "count": 0 },
      { "value": "files", "count": 0 }
    ],
    "protocol": [{ "value": "http", "count": 3 }]
  },
  "total": 3
}
```

`results` is `null` if nothing matches. `params` identifies the result, `fragments` has the matched text
with the matches in `<mark>`, and `time` is in UTC. A filter such as `type:event` gives no matched text.

- **Order:** `recorded` results come newest first, all others by score.
- **Operations:** an HTTP operation is one result, however many responses it documents. `statusCode:404`
  finds it, but the result has no status, because a documented response isn't an event.
- **`event`:** a recorded result has the event as `GET /api/events` returns it, with `failure` for a
  failed one, see [Failed events](#failed-events). Some failures are only known after Mokapi indexed the
  event, so read them from `event`. If Mokapi doesn't keep the event any more, the field is missing.
- **`facets`:** `group` has the number of results of each group. It follows the text and the protocol.
  `protocol` has the protocols with results and follows the text only, so you can switch the protocol
  without losing the other options.

| Status | Description                                                                              |
|--------|------------------------------------------------------------------------------------------|
| 200    | The results                                                                              |
| 400    | The text can't be read (for example an open quote), an unknown `group`, a `limit` or `index` that isn't a number, or search is turned off |
| 500    | Any other error of the search                                                            |

Errors use the format `{ "message": "..." }`.

### LDAP entry

`GET /api/services/ldap/{service}/entry?dn=<dn>` returns one entry of the running directory,
including changes that clients made since the start. The DN is compared without regard to case and
spaces. An empty `dn=` is the root entry.

```bash
curl -g 'http://localhost:8080/api/services/ldap/HR%20Employee%20Directory/entry?dn=uid=ajohnson,ou=people,dc=hr,dc=example,dc=com'
```

```json
{
  "dn": "uid=ajohnson,ou=people,dc=hr,dc=example,dc=com",
  "attributes": {
    "cn": ["Alice Johnson"],
    "userPassword": ["********"]
  }
}
```

Mokapi replaces every value of a password attribute (`userPassword`, with or without options) with
`********`. A request without `dn` answers `400`, an unknown service or entry `404`.

## Configs

`GET /api/configs` returns the files that Mokapi uses, see
[Dashboard](/docs/configuration/dynamic/overview.md#dashboard), and `GET /api/configs/{id}` returns
one of them. A file that failed to load has the field `error`, all others don't:

```json
{
  "id": "6f5cab53-9f51-4bbe-bb32-fe41ee71d542",
  "url": "file:///Users/anna/mocks/orders/asyncapi.yaml",
  "provider": "file",
  "time": "2026-12-27T10:08:32Z",
  "error": {
    "message": "could not find expected ':'",
    "line": 17,
    "activeSince": "2026-12-27T10:02:11Z"
  }
}
```

| Field       | Description                                                                          |
|-------------|--------------------------------------------------------------------------------------|
| message     | Why the file failed to parse or validate, or why a script failed while it was loaded. It has one line per error. |
| line        | Line of the first error. Missing if the line is unknown or the error is in another file, and for `.tmpl` files and Lua scripts. |
| activeSince | When Mokapi loaded the version that it still uses. Missing if there is none, for scripts, and for a data file that only scripts import or open. |

A file that only has parts of a specification, such as schemas without an `info.title`, has no
`error` while a specification references it.

Errors in event handlers and jobs don't set `error`, see [Failed events](#failed-events).

`GET /api/configs/{id}/data` returns the content that Mokapi read last. For a failed file that's the
broken content, not the version still in use. An unknown `id` returns `404`.

## System memory

`GET /api/system/memory` shows how much memory Mokapi uses and which event stores hold how much of it. Use it to
find out which path or topic fills the memory, and whether
[`--event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size) is too high for your container.
The [System view](/docs/get-started/dashboard.md#memory) of the dashboard shows the same data.

```bash
curl http://localhost:8080/api/system/memory
```

```json
{
  "go": { "heap": 98000000, "system": 141000000, "memoryLimit": 471859200 },
  "container": { "usage": 164000000, "limit": 536870912 },
  "eventStores": {
    "default": {
      "size": 500,
      "streamSize": 1000,
      "sizeFrom": { "entry": "default", "key": "event.store.default.size" }
    },
    "groups": [
      {
        "type": "http",
        "name": "Swagger Petstore",
        "size": 500,
        "streamSize": 1000,
        "sizeFrom": { "entry": "default", "key": "event.store.default.size" },
        "stores": [
          { "kind": "path", "name": "/pet", "events": 90, "max": 500, "bytes": 5529600 },
          { "kind": "stream", "name": "/events", "events": 640, "max": 1000, "bytes": 524288 },
          { "kind": "none", "events": 3, "max": 500, "bytes": 6144 }
        ]
      }
    ]
  },
  "searchIndex": {
    "state": "ready",
    "location": "/tmp/mokapi/index",
    "inMemory": false,
    "documents": 1284,
    "bytes": 18874368
  }
}
```

All sizes are in bytes.

| Field       | Description                                                                          |
|-------------|--------------------------------------------------------------------------------------|
| go          | `heap` is the memory of live and not yet collected Go objects, the number of the memory usage in the dashboard. `system` is the memory Mokapi took from the operating system and didn't give back. `memoryLimit` is `GOMEMLIMIT`. |
| container   | `usage` and `limit` of the memory cgroup Mokapi runs in, for example a Docker or Kubernetes limit. |
| eventStores | The event stores, see below                                                          |
| searchIndex | The state of the [search index](#search), see below                                  |

### Values that can be missing

Mokapi leaves out a value that it can't tell, so check for the field before you use it:

- `go.memoryLimit` is missing if `GOMEMLIMIT` isn't set.
- `container` is missing outside a container, on a platform without cgroups (Windows, macOS), and if Mokapi can't read the
  files of the cgroup. Mokapi reads cgroup v2 and v1. `container.limit` is missing if the container has no memory limit.
  The usage doesn't include the file cache that the kernel gives back, like `kubectl top`. It can still differ
  from the number that Docker shows.
- `eventStores.groups[].streamSize` and `eventStores.default.streamSize` are only set where streams exist, in the default
  and in HTTP groups. `sizeFrom.key` is missing if the size is the built-in value, and `sizeFrom.source` if Mokapi doesn't know who set it.
- `name` is missing for a group or store that has none, for example the group `log`.
- `searchIndex.documents` and `bytes` are missing while the index is building and after it failed. `bytes` is also
  missing for an index in memory, which has no size on disk. `location` is missing for an index in memory.

### Event stores

`default` is the size that applies to every API without an entry of its own. `groups` has one entry per type and name,
because two APIs of different protocols can have the same name. A group has the `size`, `streamSize` and `sizeFrom` of
its API and its `stores`.

`sizeFrom` tells where the size comes from. `entry` is `api` (the entry of the API itself), `default` (the entry
`default`) or `builtin`. `key` is the key in the configuration file, for example `event.store.default.size`, see
[`--event-store-<name>-size`](/docs/configuration/static/cli-flags#event-store-name-size). `source` and `name` tell
who set the value at that key, taken from [Startup configuration](#startup-configuration): `source` is `cli`, `env`,
`file`, `arg` or `default`, and `name` is the flag or environment variable, for example `MOKAPI_EVENT_STORE_DEFAULT_SIZE`.
They are missing if the size is the built-in value, and `name` is also missing for `file` and `default`.

| Group `type`                      | Stores                                                                   |
|-----------------------------------|--------------------------------------------------------------------------|
| `http`                            | One per path, webhook and stream of a path, and one for requests without a path |
| `kafka`, `mqtt`, `websocket`      | One per topic or channel, and one for events without one                 |
| `ldap`, `mail`                    | One for the API                                                          |
| `job`                             | One per job, the group has the name of the job                           |
| `log`                             | The log lines that Mokapi stores as events                               |
| `httpClient`                      | The outgoing HTTP requests of scripts                                    |
| `other`                           | Stores that belong to no API. The `name` of the store is its namespace.  |

| Store field | Description                                                                          |
|-------------|--------------------------------------------------------------------------------------|
| kind        | `path`, `webhook`, `stream`, `topic`, `channel`, `job` or `none`. `none` holds the events of the API that have no path or topic. |
| name        | The path, webhook, topic, channel or job. Missing for `none`.                        |
| events      | The number of events in the store now                                                |
| max         | The number of events the store keeps, see [`event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size) |
| bytes       | The estimated size of these events                                                   |

The size is an estimate. Mokapi adds up the data that an event keeps: bodies, headers, keys and values, messages and log
lines. It doesn't count the overhead of the Go runtime, the search index or the other parts of an event. Add the
numbers up to see which store is the largest, but don't expect them to match `go.heap`. Mokapi reads the estimate and the
heap one after the other, so the estimate can even be above the heap. Reading it never delays a request to your mock.

The mails of a mailbox aren't part of the estimate, only the events of the mail server. Their number is limited by
`maxInboxMails`, see [Mail](/docs/mail/overview.md).

### Search index

`searchIndex.state` is one of:

| State    | Description                                                                          |
|----------|--------------------------------------------------------------------------------------|
| off      | Search is turned off with [`--api-search-enabled`](/docs/configuration/static/cli-flags#api-search-enabled) |
| building | The index isn't ready yet. The request doesn't wait for it.                          |
| ready    | The index answers queries                                                            |
| failed   | The index couldn't start, `reason` has the error                                     |

## Startup configuration

`GET /api/system/config` shows how Mokapi was started: which configuration file it read and, for each value that was
set, where it comes from. Use it to find out why Mokapi uses a value that you didn't expect, for example inside a pod where
a flag, an environment variable and a file all set the same option. For the order of the sources see
[Precedence](/docs/configuration/overview.md#precedence).
The tab [Startup](/docs/get-started/dashboard.md#startup) of the dashboard shows the same data.

```bash
curl http://localhost:8080/api/system/config
```

```json
{
  "configFile": "/etc/mokapi/mokapi.yaml",
  "values": [
    {
      "key": "log.level",
      "value": "debug",
      "source": "cli",
      "name": "--log-level",
      "replaces": [
        { "source": "env", "name": "MOKAPI_LOG_LEVEL", "value": "warn" },
        { "source": "file", "value": "info" }
      ]
    },
    { "key": "providers.http.urls[0]", "value": "https://example.com/spec.yaml?token=••••••", "secret": true, "source": "arg" },
    { "key": "rootCaKey", "value": "••••••", "secret": true, "source": "file" },
    { "key": "api.dashboard", "value": "true", "source": "default" }
  ]
}
```

| Field      | Description                                                                          |
|------------|--------------------------------------------------------------------------------------|
| configFile | The absolute path of the configuration file that Mokapi read. Missing if it found none. |
| searched   | The absolute paths where Mokapi looked for a file, see [Configuration File](/docs/configuration/overview.md#configuration-file). Only set if it found none. |
| values     | The values that were set, ordered by key, then the defaults, ordered by key          |

Mokapi lists every value with these fields:

| Value field | Description                                                                          |
|-------------|--------------------------------------------------------------------------------------|
| key         | The key in the configuration file, for example `api.port`. An item of a list has its index, for example `providers.git.repositories[0].url`. |
| value       | The value as text, also for numbers and booleans. Masked if it is secret.            |
| secret      | `true` if Mokapi masked the value, fully or partly. Missing otherwise.               |
| source      | `cli` (flag), `env` (environment variable), `file` (configuration file), `arg` (positional argument) or `default` |
| name        | The flag, for example `--log-level`, or the environment variable, as written. Only for `cli` and `env`. |
| replaces    | The values of other sources that this one replaced, the last one first, each with `source`, `name` and `value`. Missing if nothing was replaced. |

A value that no source set has the source `default`, an empty default isn't listed. A value that you set to the default value, `0` or `false` is
listed with its real source, not as `default`.

A positional argument is listed under the key it sets: a file or directory under `providers.file.filenames`, an HTTP URL
under `providers.http.urls`, a Git URL under `providers.git.urls` and an npm package under `providers.npm.packages`. Its
source is `arg`.

A list that a higher source replaces is listed at the first item of the new list, and the old items are in `replaces`.
A flag that adds to a list, such as `--config`, replaces nothing.

### Secrets

The API has no authentication and answers every origin unless you restrict them, see [CORS](#cors). Any web page in a
browser on your machine can read this endpoint, so Mokapi masks secrets before the API gets the values. The same
masking applies to the values in `replaces`. A masked value is shown as `••••••`.

| Kind of value | What Mokapi shows |
|---------------|-------------------|
| Keys and certificates: `rootCaKey`, `rootCaCert`, `certificates.static[].key` and `cert`, the `privateKey` of a GitHub app and the CA of the HTTP provider | The path if the file exists. Otherwise `••••••`, because Mokapi would use the value as content. A certificate is masked like a key, as the file can contain the private key. |
| URLs: Git, HTTP, the proxy of the HTTP provider | The URL without user and password and without the fragment. The names of the query parameters stay, their values are `••••••`. |
| File names, npm packages and module aliases | As they are. A URL in them is masked like the URLs above. |
| Inline configs (`configs`) | Only the number and size, for example `1 inline config, 2.3 KB` |
| Everything else, such as ports, paths, log level and flags | As it is |

Mokapi masks the whole value instead of a part in these cases, because it can't tell where a secret starts or ends:

- The value isn't a URL with a scheme, for example `user:pw@proxy:3128` as the proxy.
- The value holds several URLs, for example a replaced list that was written as one text.
- A `@` follows the host, which means the URL was cut at a `/`, `?` or `#` inside a password.
- A query parameter has no `=` or an unusual name.

A flag or environment variable can hand over a file with `file:`, for example `--root-ca-key file:/certs/ca.key`. The
report works with the value as you wrote it, never with the content of the file: for a key you see the path if the file
exists, otherwise `••••••`.

A value that Mokapi can't assign to a known option is masked as well.

## Override an operation

`/api/services/http/{api}/override` reads, sets and removes the override of one operation, the
same one that the dashboard sets, see [Override an operation](/docs/http/dashboard.md#override-an-operation).
An override changes the status code of the response, delays it, or both, after all scripts ran.
It changes state, so apart from the internal playground endpoints it is the only place where the API
accepts `PUT` and `DELETE`. Every other path answers these methods with `405`.

`{api}` is the `info.title` of the OpenAPI specification. The operation is addressed by two query
parameters:

| Parameter | Description                                                                          |
|-----------|--------------------------------------------------------------------------------------|
| method    | HTTP method of the operation, case-insensitive                                       |
| path      | The path as written in the specification, for example `/pets/{petId}`, not a request path |

Curl treats `{` and `}` as a pattern, so use `-g` or write `%7B` and `%7D`:

```bash
curl -g -X PUT "http://localhost:8080/api/services/http/Petstore/override?method=get&path=/pets/{petId}" \
  -H "Content-Type: application/json" \
  -d '{"statusCode": 503, "delay": 2000}'
```

| Field      | Description                                                                       |
|------------|-----------------------------------------------------------------------------------|
| statusCode | A status code between 100 and 599 that the operation defines, directly, as a range (`4XX`) or as `default`. Omit it to keep the status of the handlers. |
| delay      | Milliseconds Mokapi holds the response back. Omit it for no delay.                |

Send at least one of them. A new `PUT` replaces the override of the operation. Mokapi answers with
the override:

```json
{
  "method": "get",
  "path": "/pets/{petId}",
  "statusCode": 503,
  "delay": 2000,
  "since": "2026-12-22T10:15:30.123456+01:00"
}
```

`GET` returns the same object. `DELETE` removes the override and answers with `204`, also if the
operation had none.

```bash
curl -g "http://localhost:8080/api/services/http/Petstore/override?method=get&path=/pets/%7BpetId%7D"
curl -g -X DELETE "http://localhost:8080/api/services/http/Petstore/override?method=get&path=/pets/{petId}"
```

| Status | Description                                                                          |
|--------|--------------------------------------------------------------------------------------|
| 200    | `GET` and `PUT`: the override                                                        |
| 204    | `DELETE`: the override is removed                                                    |
| 400    | A missing `method` or `path`, invalid JSON or an empty body, neither `statusCode` nor `delay`, a code outside 100 to 599, a code the operation doesn't define, or a negative `delay` |
| 404    | The API or the operation doesn't exist. `GET` also answers `404` with `{ "message": "no override for GET /pets/{petId}" }` if the operation has none. |

Errors use the format `{ "message": "..." }`, except for an unknown API, which answers `404` without a body.

What the override does to a response:

- It applies after all handlers, also after `stopPropagation()`. Mokapi rebuilds the response from the
  specification like [`response.rebuild(status)`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md#rebuilding-a-response)
  and then waits for the delay.
- A request that fails validation keeps its error response (`500`).
- If a handler started a stream, Mokapi doesn't apply the override.
- Mokapi keeps overrides in memory, one per operation. They survive a reload of specs and scripts while the
  operation and the status exist, and are gone after a restart.
- The response has no marker header.

The override also appears in the data of the dashboard. The operations in `GET /api/services/http/{api}`
and `GET /api/services/http/{api}/operations` have an `override` object with `statusCode`, `delay` and
`since`. The data of an HTTP event in `GET /api/events` has an `override` object with `statusCode` and
`delay` if the override changed the request. If it was skipped because of a stream, `skipped` is `"stream"`.
The `trace` of the event has a step of kind `override` with the status code, the delay and the changes.

Like all endpoints, this one has no authentication, see [CORS](#cors). By default a web page in any browser
on your machine can set an override. Restrict the origins with `--api-cors-origins` if that matters.

## Validate a request and response

`POST /api/services/http/validate` checks an HTTP request and its response against the
OpenAPI contracts loaded in Mokapi. Use it to verify that the traffic of your application,
or the output of a test, matches the specification. The endpoint has no side effects: Mokapi
doesn't create an event or a metric and doesn't run any script.

```bash
curl -X POST http://localhost:8080/api/services/http/validate \
  -H "Content-Type: application/json" \
  -d '{
    "api": "Petstore",
    "request": {
      "method": "POST",
      "url": "/pet",
      "headers": { "Content-Type": "application/json" },
      "body": "{\"name\": \"Rex\"}"
    },
    "response": {
      "statusCode": 200,
      "headers": { "Content-Type": "application/json" },
      "body": "{\"id\": 1}"
    }
  }'
```

| Field                | Required | Description                                                             |
|----------------------|----------|-------------------------------------------------------------------------|
| api                  | no       | `info.title` of the OpenAPI specification. Without it, Mokapi searches all HTTP APIs. |
| partialResponse      | no       | `true` to validate the response body without `required` and `dependentRequired`. Available since Mokapi 0.60.0. See [Partial responses](#partial-responses). |
| request.method       | yes      | HTTP method, case-insensitive                                           |
| request.url          | yes      | Path and query string, for example `/pet/1?verbose=true`. An origin is ignored. |
| request.headers      | no       | Object with header names and string values                              |
| request.body         | no       | Request body as a string                                                |
| response.statusCode  | yes      | HTTP status code                                                        |
| response.headers     | no       | Object with header names and string values                              |
| response.body        | no       | Response body as a string                                               |

Header values and bodies are always strings. Mokapi converts header values to the type defined
in the specification, so the value `"5"` is valid for an integer header.

### Result

If the request is well-formed, Mokapi answers with status `200`, even if the validation fails.

```json
{
  "valid": false,
  "operation": {
    "api": "Petstore",
    "method": "POST",
    "path": "/pet"
  },
  "errors": [
    {
      "location": "request.body",
      "schema": "#/required",
      "path": "",
      "keyword": "required",
      "message": "required properties are missing: email"
    }
  ]
}
```

| Field     | Description                                                                          |
|-----------|--------------------------------------------------------------------------------------|
| valid     | `true` if `errors` is empty                                                          |
| partialResponse | `true` if the request asked for partial responses. Not present otherwise. Mokapi sets it in every result, also if no operation matches or several APIs match. |
| operation | The matched operation: `api`, `method` in uppercase and `path` as written in the contract. Missing if no operation matches. |
| errors    | List of violations, an empty array if the request and response are valid             |

Each error has a `location` and a `message`. A schema violation also has:

| Field   | Description                                                                              |
|---------|------------------------------------------------------------------------------------------|
| schema  | JSON pointer to the failed keyword in the schema                                         |
| path    | JSON pointer to the value in the checked data, `""` for the whole of it                  |
| keyword | The violated schema keyword, for example `required` or `type`                            |

A failed `oneOf`, `anyOf` or `allOf` has an entry of its own, followed by one entry for each of its reasons.
The list isn't limited.

| Location                  | Checks                                              |
|---------------------------|-----------------------------------------------------|
| operation                 | No operation found, or several APIs match           |
| request.path.`<name>`     | Path parameter                                      |
| request.query.`<name>`    | Query parameter                                     |
| request.header.`<name>`   | Request header                                      |
| request.cookie.`<name>`   | Request cookie                                      |
| request.body              | Request body                                        |
| response.status           | No response defined for the status code             |
| response.header.`<name>`  | Response header                                     |
| response.body             | Response body                                       |

If the contract defines no `content` for the response's status code, for example
`'503': { description: Service Unavailable }`, Mokapi validates only the status and the headers.
It ignores the body and the `Content-Type` header, so they cause no `response.body` error.
A media type without `schema`, for example `application/json: {}`, accepts any body, including
an empty one, when the `Content-Type` header matches it. Without the header, see below.

### Partial responses

Set `"partialResponse": true` if the response is only part of the real one, for example a mock
in a Storybook story that delivers only the properties it needs. Mokapi then validates the
response body without `required` and `dependentRequired`, on every nesting level, so a missing
property is no error. If several `oneOf` subschemas match, the first match wins and the body is
valid. A body that matches none of them is still an error.

Mokapi still checks everything the body contains: types, formats, enums, `additionalProperties`
and ranges. The request, including parameters and body, stays strict. Required response headers
and `response body is required` are still reported.

`oneOf` variants that differ only by their required properties can't be told apart by a partial
body, so any partial body matches them.

```bash
curl -X POST http://localhost:8080/api/services/http/validate \
  -H "Content-Type: application/json" \
  -d '{
    "api": "Petstore",
    "partialResponse": true,
    "request": { "method": "GET", "url": "/pet/1" },
    "response": {
      "statusCode": 200,
      "headers": { "Content-Type": "application/json" },
      "body": "{\"name\": \"Rex\"}"
    }
  }'
```

The result contains `"partialResponse": true`. A client can use this to detect a Mokapi
version that doesn't support the option. Mokapi versions before 0.60.0 ignore the field and
validate strictly.

### Finding the operation

Mokapi resolves the operation like it does for a mock request: a literal path wins over a
parameterized one, and the path of the `servers` URL is the base path of the API. The base
path is matched case-insensitively. A server URL with variables, such as
`https://{env}.example.com/v1`, is not supported and never matches.

If no operation matches, the result has `valid: false`, no `operation` and a single error with
the location `operation`. If operations in several APIs match, the error lists these APIs and
you set `api` to choose one.

### What is checked

Request parameters and the request body are validated, and Mokapi reports all errors instead
of stopping at the first. Extra headers are allowed. Security requirements aren't checked.

For the response, Mokapi checks that the status code is defined, the response headers and the
body. Header names are case-insensitive. A `Content-Type` header defined in the specification is
ignored, as OpenAPI requires.

The content type of the body must be defined for the status code, whatever the type is. Only
JSON bodies (`application/json` and `+json` types) are validated against the schema. Bodies
of other types, such as XML or plain text, are not checked.

A `HEAD` operation must be defined as `head:` in the specification. Mokapi doesn't validate its
response body.

If the response has no `Content-Type` header and the status code defines content, Mokapi works
as follows:

- An empty body gives the error `response body is required`, unless one of the media types has
  no `schema`.
- Otherwise Mokapi tries each media type defined for the status code. If none fits, the error is
  `no matching content type defined`. If the status code defines exactly one JSON media type,
  Mokapi reports the schema errors of that type instead.

### Status codes

| Status | Description                                                                   |
|--------|-------------------------------------------------------------------------------|
| 200    | The request was validated. Check `valid` in the body.                         |
| 400    | Invalid JSON, a missing `request`, `response`, `request.method`, `request.url` or `response.statusCode`, or an unparseable `request.url` |
| 404    | The API in `api` doesn't exist                                                |
| 405    | The HTTP method is not `POST`                                                 |

Errors use the format `{ "message": "api 'Petstore' not found" }`.

### CORS

By default, the API allows requests from any origin, so a browser application on another origin, for
example Storybook, can call the endpoint. An `OPTIONS` request to any `/api/...` path
answers with `204` and these headers:

```
Access-Control-Allow-Origin: *
Access-Control-Allow-Methods: GET, POST, PUT, DELETE
Access-Control-Allow-Headers: Content-Type
```

To allow only the origins you trust, set
[`--api-cors-origins`](/docs/configuration/static/cli-flags#api-cors-origins):

```yaml
api:
  cors:
    origins:
      - http://localhost:6006
```

With a list that doesn't contain `*`, the API behaves as follows:

- A request with a listed `Origin` runs as usual. The response has `Access-Control-Allow-Origin` with that
  origin and `Vary: Origin`. The preflight answer is the same as above, with the origin instead of `*`.
- A request from the same origin, such as the dashboard's own calls, and a request without an `Origin`
  header, such as curl or a script, run as usual.
- Any other `Origin`, including `null`, gets `403` with a plain-text message before a handler runs. This also
  applies to `OPTIONS` requests, the dashboard files, and the health check and MCP server on the same port.
- An empty list allows only same-origin requests and requests without an `Origin` header.

Mokapi treats `Origin` equal to `http://` plus the `Host` header as same-origin. Behind a reverse proxy that
rewrites `Host` or terminates TLS, list the origin that the browser uses for the dashboard, see
[Running the Dashboard Behind a Reverse Proxy](/docs/configuration/use-cases/reverse-proxy.md#cors-and-the-dashboard-origin).
An entry without a scheme or with a path stops Mokapi at startup.

## Validate a WebSocket message

`POST /api/services/websocket/validate` checks one WebSocket message against the AsyncAPI
contracts loaded in Mokapi. Use it to verify that what a client sends, or what a mocked server
answers, matches the channel's message payload. Available since Mokapi 0.62.0. Like the HTTP
endpoint, it has no side effects: Mokapi doesn't create an event or a metric, doesn't run a
script and doesn't open a channel instance.

```bash
curl -X POST http://localhost:8080/api/services/websocket/validate \
  -H "Content-Type: application/json" \
  -d '{
    "api": "Chat API",
    "url": "/rooms/general",
    "direction": "send",
    "data": "{\"type\": \"welcome\", \"text\": \"Hi\"}"
  }'
```

| Field     | Required | Description                                                             |
|-----------|----------|-------------------------------------------------------------------------|
| api       | no       | `info.title` of the AsyncAPI specification. Without it, Mokapi searches all WebSocket APIs. |
| url       | yes      | Path and optional query of the connection, for example `/rooms/general`. See [Finding the channel](#finding-the-channel). |
| direction | yes      | `send` or `receive`, see below                                          |
| data      | no       | The message as a string. An empty string is validated like any other message. |

`direction` is the `action` of the AsyncAPI operation, seen from the server. `send` is a
message from the server to the client, `receive` one from the client to the server. This is
the opposite of the direction column in the dashboard's WebSocket log, which names the message
from the client's view.

### Message result

If the request is well-formed, Mokapi answers with status `200`, even if the validation fails.

```json
{
  "valid": false,
  "operation": {
    "api": "Chat API",
    "channel": "/rooms/{room}",
    "operation": "sendWelcome",
    "message": "welcome"
  },
  "errors": [
    {
      "location": "message.payload",
      "schema": "#/required",
      "path": "",
      "keyword": "required",
      "message": "required properties are missing: text"
    }
  ]
}
```

| Field     | Description                                                                          |
|-----------|--------------------------------------------------------------------------------------|
| valid     | `true` if `errors` is empty                                                          |
| operation | The matched message: `api`, `channel` as written in the contract, `operation` (the operation's name, empty for a channel without operations) and `message`. Missing if no channel or operation matches. |
| errors    | List of violations, an empty array if the message is valid                           |

Each error has a `location` and a `message`. A schema violation also has `schema`, `path` and `keyword`, as
in the [result of the HTTP validation](#result).

| Location        | Checks                                                                  |
|-----------------|-------------------------------------------------------------------------|
| operation       | No channel found, no operation for the direction, or several APIs match |
| message.payload | The message against the payload schema                                  |

### Finding the channel

Mokapi finds the channel like it does for a real connection: only the path of `url` counts,
compared with the channel `address`. A literal address wins over a parameterized one such as
`/rooms/{room}`. The host and the path of the `servers` entry are ignored, and so is the
query: Mokapi doesn't validate it against `bindings.ws.query`. Only channels that are available
for the `ws` protocol take part.

If no channel matches, the result has `valid: false`, no `operation` and a single error with the
location `operation`. The same happens if the channel has no operation for the `direction`. If
channels in several APIs match, the error lists these APIs and you set `api` to choose one.

A channel without any operation is checked against all its messages.

### Choosing the message

Mokapi validates the data against the payload of every message that the channel's operations
allow for the `direction`. The message is valid as soon as one payload accepts it, and the
result names that message. If none accepts it, the result names the message with the fewest
errors, the first one if several are equally close.

### Message status codes

| Status | Description                                                                   |
|--------|-------------------------------------------------------------------------------|
| 200    | The message was validated. Check `valid` in the body.                         |
| 400    | Invalid JSON, a missing `url` or `direction`, a `direction` other than `send` or `receive`, or an unparseable `url` |
| 404    | The API in `api` doesn't exist                                                |
| 405    | The HTTP method is not `POST`                                                 |

Errors use the format `{ "message": "api 'Chat API' not found" }`. The endpoint allows requests
from any origin unless you restrict them, see [CORS](#cors).

## Stream messages

Every item of a [streamed response](/docs/http/streaming-responses.md) is stored as its own event with the trait
`type=stream-message`. The request event has `type=request` and, in `response.eventCount`, the number of items sent.
To read the messages of a stream, query `GET /api/events` with the ID of the request event as `traits[streamId]`:

```bash
curl "http://localhost:8080/api/events?traits[streamId]=3b241101-e2bb-4255-8caf-4136c566a962&size=50"
```

Mokapi returns the messages newest first and in pages (`page`, `size`), like other events. Add `order=oldest` to
read them in the order Mokapi sent them:

```bash
curl "http://localhost:8080/api/events?traits[streamId]=3b241101-e2bb-4255-8caf-4136c566a962&order=oldest&size=50"
```

`order` is `newest` (default) or `oldest` and works for every events query, not only for stream messages. Mokapi
applies it before paging, so page 1 with `order=oldest` holds the oldest events and `total` stays the same. Any other
value returns `400` with `{ "message": "invalid query parameter 'order'" }`.

Each item has the
`index`, `offset`, `event`, `id`, `retry`, `data` and `truncated` fields described in
[Events](/docs/http/streaming-responses.md#events). Without `traits[streamId]`, `GET /api/events` doesn't return stream
messages. They also don't appear in the request log, the counts or the search. How many messages Mokapi keeps per path
is set by `streamSize`, see [Keeping messages](/docs/http/streaming-responses.md#keeping-messages).
