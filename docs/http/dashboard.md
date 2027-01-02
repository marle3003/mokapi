---
title: Analyze your mocked HTTP API in Dashboard
description: See the endpoints of your mocked HTTP APIs in the dashboard, inspect the requests Mokapi handled and filter them by method, URL, status code or header.
---
# Analyze your mocked HTTP API in Dashboard

Every HTTP API that Mokapi mocks gets its own view in the dashboard: its endpoints, the requests
Mokapi handled for it and the files it was loaded from.

## Overview of your mocked HTTP API

Mocked HTTP APIs are listed in the HTTP group of the sidebar, with their number of requests. If an
API has failed requests, the entry shows their number, for example `4 failed`. Click the entry to
open the view of the API in a tab.

The view has two sides. On the left are the header with the type and the name of the API, with
**Export** at the end, the sub tabs and the list of the selected sub tab. On the right is the selected
path or webhook, or the overview of the API while nothing is selected. **Export** downloads the API as an
OpenAPI specification or as a [Bruno collection](/docs/http/export-bruno.md). The overview shows the
description, the version and the contact, the errors of the specification and the last failed
requests, see [Overview of the API](#overview-of-the-api).

The view has up to six sub tabs. Switch between them with a click or with the arrow keys left and
right, **Home** and **End**. The first sub tab shows the number of its entries. If the left side is too
narrow for all of them, the row scrolls sideways.

| Sub tab  | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Paths    | The list of all paths with the number of requests and failed requests. A click shows the path on the right, see [Path view](#path-view). |
| Webhooks | The list of the webhooks of the specification, and the latest calls on the right, see [Webhooks](#webhooks). Only shown if the specification defines webhooks. |
| Requests | The log of the incoming requests for this API on the left and the selected request on the right, see [Request log](#request-log) |
| Streaming | The streamed responses of this API, see [Streaming](#streaming). Only shown if an operation can stream. |
| Servers  | The server URLs from the specification, where the API is available              |
| Configs  | The files Mokapi loaded for this API, for example the specification and patches  |

Paths, Webhooks, Requests and Streaming have a list with an entry beside it. **Servers** and **Configs** show their
content in the full width below the header and the sub tabs.

Click the **HTTP** heading in the sidebar to open the HTTP page. It shows the
[metrics](#metrics), the list of all HTTP APIs and the log of all their requests. The list has the
columns Name, Description, **Requests**, **Failed** and **Last**. **Last** shows `never` if the API has
had no request yet.

**Last** shows only the time for a request made today, month, day and time for an earlier
day this year, and only the date for an earlier year. Hover over the value to see the full
timestamp, and over the column header to see what it means.

## Paths list

Each path is one line with its name, the number of failed requests (for example `2 failed`, in red, only
if there are any) and the number of requests. A request counts as failed if Mokapi answered it with its
own error, for example because no endpoint matches or the request is invalid. A request count of zero
is muted. The list shows no method badges, because the path on the right shows its methods. A long path
breaks after a `/` and isn't cut off. Hover over a path to see its summary.

If all operations of a path are deprecated, the path is shown muted and struck through.

Type in the field above the list to filter the paths by path or summary. The filter ignores case and
works together with the tag filter. If no path matches, the list shows `No match for "<text>"` and a
**Clear filter** button, and the path on the right stays. If your specification has tags, **Tags** and the
switch **A-Z** / **By tag** are next to the field, see
[Group endpoints by tag](#group-endpoints-by-tag).

Click a path to show it on the right. The list keeps its filter, its scroll position and its focus,
and the selected path is marked. Each path you open is a step in the browser history. A click stays in
the current dashboard tab, Ctrl+click, Cmd+click and middle click open a new one. With the focus in the
list, the arrow keys up and down move to the next path and `Enter` opens it. See
[Service view](/docs/get-started/dashboard.md#service-view) for how the two sides, the keyboard and
narrow windows work.

In a window with little room, below 760 px right of the sidebar, the view shows either the list or the
path. The button above the title of the path, **Paths**, leads back to the list.

## Overview of the API

The right side shows the overview while no path or webhook is selected, and again after a click on the
name of the API in the header. It has no address of its own. It shows:

- the description, the version and the contact from the specification
- the errors of the specification, if there are any
- **Failed last**, the last 5 failed requests with time, method and path, the reason and the status.
  A click opens the request in the **Requests** sub tab. Webhook calls aren't listed. Without a failure
  the section says `Nothing failed.`, and `No requests yet.` if the API has had no request.

In a window with little room, the link **Overview** above the list opens the overview in the full
width.

If Mokapi can't load the API, for example because it was removed or renamed, the view shows a message
with a **Try again** button instead of the tabs, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

<img src="/docs/http/dashboard-mock-rest-api.png" width="700" alt="The Petstore API with its Paths list on the left and the overview with the description, the version and the last failed requests on the right" />

## Metrics

The HTTP page starts with three tiles: **Requests**, **Errors** and **Last Request**. **Errors** is
red when it's greater than 0 and shows the error rate in percent below the value, or `-` if there
were no requests. **Last Request** shows the time of the latest request as relative time (for
example "2 minutes ago") with the absolute time below it, or `-` if there was no activity yet.

The values cover all HTTP APIs, and a value that doesn't exist yet shows `0`. They update with
[auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Path view

Click a path in the **Paths** list to open it on the right. The path view shows one path with all its
operations. A click on another path shows its first method, the selected method isn't kept. The title is
the path with a star beside it that pins the view, followed by its summary
and description. A button for each method sits below, in the order GET, POST, PUT, PATCH, DELETE,
HEAD, OPTIONS, TRACE and other methods. Click a button to switch to that method. Everything below the
buttons then belongs to it. The address changes too, for example `.../paths/pet/post`, so the back
button, a reload and a copied link return to the same method. The address of the path without a
method (`.../paths/pet`) shows the first method.

<img src="/docs/http/dashboard-path-view.png" width="700" alt="The Paths list beside the path view of /pet with the method buttons POST and PUT, the Parameters and Security sections, and the request body above the response of POST" />

A method button shows `invalid` if the specification has errors for that method, the number of failed
requests (for example `2 failed`) and an `override` badge if the method has an
[override](#override-an-operation). A deprecated method has a warning triangle. Below the buttons, a
line shows the requests, the failed requests and the last request of the selected method.

For the selected method the view shows, from top to bottom:

- The summary, description and `operationId` of the method and a `deprecated` mark.
- **Parameters**, the table of path, query, header and cookie parameters. Without parameters it reads
  "This method has no parameters."
- **Security**, only if the method has security requirements: its own `security`, otherwise the
  global one. A method with `security: []` has no section.
- **Request body** and **Response** side by side if the right side is at least 700 px wide (a
  window of about 1550 px with the sidebar open), otherwise below each other. Each has the schema
  and, below it, the content type, **Expand** and **Example & Validate**. A method without a body says "This method has no
  request body." The status codes of the responses are buttons in the row of the **Response** title.
  If the response defines headers, **Headers** lists them below its schema.
- **Override**, see [Override an operation](#override-an-operation).
- **Requests for GET** (or the selected method), the log of this method only.

**Example & Validate** generates an example from the schema and validates your own data, see
[Generate sample data](/docs/get-started/dashboard.md#generate-sample-data-from-the-specification).
The specification can have errors for the path or a method. They are listed below the title. If all
methods of the path are deprecated, the title shows `deprecated`. A path without operations says
"This path has no operations."

## Override an operation

The **Override** section of the path view changes the response of the selected method without
touching your spec or your scripts. Use it to see how your client reacts to a `503` or to a slow
response while the app is running.

<img src="/docs/http/dashboard-operation-override.png" width="700" alt="The Override section of an operation with a status of 404, a delay of 1500 ms and the active override" />

| Field  | Description                                                                              |
|--------|------------------------------------------------------------------------------------------|
| Status | A response defined for the operation, or `no change`. For `default` and ranges such as `4XX`, a second field takes the concrete code. |
| Delay  | Milliseconds Mokapi waits before it sends the response. Empty or `0` is no delay.        |

The section is one line with the heading **Override**. Click it to open the form. It is open
while an override is active. Choose a status, a delay or both and click **Apply**. **Remove**
deletes the override. The form shows "Active since" with the time you set it. The status list contains only the responses of the
specification, so you can't pick a code that the operation doesn't define.

An override applies after all [Mokapi Scripts](/docs/http/scripting.md), also after a handler
called `stopPropagation()`. Mokapi rebuilds the response from the specification, like
[`response.rebuild(status)`](/docs/javascript-api/mokapi/eventhandler/httpresponse.md#rebuilding-a-response),
with the generated data and headers of that response, and holds it back for the delay. It sets no
extra header, so the client can't tell an override from a response of the spec. Three cases are
different:

- A request that fails validation keeps its error response, the override doesn't change it.
- If a handler started a [stream](/docs/http/streaming-responses.md), Mokapi doesn't apply the
  override. The request details and the [trace](#trace) show that it wasn't applied.
- If the client closes the connection during the delay, there is nobody left to answer. The
  [trace](#trace) ends with the Override step and shows how long Mokapi waited.

The override lives in memory and is gone when Mokapi restarts. It survives a reload of the spec or
of the scripts as long as the operation and the status still exist. Otherwise Mokapi removes it and
writes a message to the log.

Methods with an override show an `override` badge on their button and in the description of the path
view. In the request log, a request that the override changed has an `override` label
after its path.

**Show as script** opens a Mokapi Script that behaves almost like the override. Save it in your
project to keep the override across restarts. The script runs after the other handlers through
`priority: -100`, but unlike the dashboard override a handler that calls `stopPropagation()` stops
it. The comment in the script says so. The form is disabled in the
[demo dashboard](/dashboard-demo), which can't write overrides.

The form uses the [REST API](/docs/configuration/dashboard-api.md#override-an-operation), so you can
set overrides from a test or a script too.

## Webhooks

If the OpenAPI specification has a `webhooks` section, the API view gets a **Webhooks** sub tab after
**Paths**. The list on the left shows the name of each webhook, with the same text filter as the paths.
It has no count, because Mokapi counts no calls per webhook. While no webhook is selected, the right
side shows **Recent Webhook Calls**: the calls of all webhooks that your
[Mokapi Scripts send](/docs/javascript-api/mokapi/webhook.md), newest first, with the webhook, method,
URL, status code, time and duration. If the receiver didn't answer, for example because it was
unreachable or the request timed out, the status code column shows `failed`. Hover over it to see the
error. In a window with little room, the link **Calls** above the list opens them in the full width.

<img src="/docs/http/dashboard-webhooks.png" width="700" alt="The Webhooks sub tab of the Petstore API with the list of webhooks on the left and the calls of all webhooks on the right, one successful and one failed" />

Click a webhook to open the webhook view on the right. It describes the operation
like the [path view](#path-view): summary, description, parameters, security, request body and
responses, with the **Example & Validate** button for the bodies. The method buttons work as in the path view,
and a click on a webhook in the list shows its first method. Below, **Recent Webhook Calls** shows
only the calls of this webhook and method. Click the name of the API to see the overview again.

Click a call to show its details on the right, with the calls on the left, or **Full details** to show them in the
full view. The details work like the [request details](#request-details), with these differences:

- They link the **Webhook** instead of an operation and the API. A click on a call in the log of a webhook filters the
  calls on the left by that webhook (`Webhook: POST newUser`), see
  [Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The button back above the call leads to the webhook, or
  to the calls of all webhooks.
- **Script** links the configuration file of the script that sent the webhook.
- A failed call shows a box with status and reason. This also happens if the receiver answered
  with a status code the webhook doesn't define or with a body that doesn't match the specification.
  The response is still shown then. The full view shows the reason in an **Error** field.
- A call without a response has the status `Not delivered` in that box, and the **Response** sub tab
  says "No response was received."
- There is no **Trace** and no sentence about how the response came about, because Mokapi records no
  trace for webhook calls.
- There is no client IP, because Mokapi sent the request.

The **Requests** sub tab, the HTTP page and the log of an endpoint show incoming requests only.
Webhook calls appear in the **Webhooks** sub tab.

## Request log

The request log lists the requests Mokapi handled for your API, newest first. It shows the requests
that Mokapi still keeps in memory and contains incoming requests only. Webhook calls are listed in
[Webhooks](#webhooks).

| Column   | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Time     | When the request arrived, with month and day if it wasn't today. Hover over it to see the full date. |
| Request  | Method, path and query on one line, cut off if it's too long. Hover over it to see the full URL. The labels `stream`, `override` and `deprecated` follow the path. |
| API      | The name of the API, only in the log of all APIs                                 |
| Status   | Status code and text, 4xx in the warning color and 5xx in the error color        |
| Duration | For example `1 ms` or `1.2 s`                                                    |

A failed request shows its reason below the path, in up to two lines. For a validation error, this is the
[first violation](/docs/get-started/dashboard.md#validation-errors), for example
`/photoUrls/0: invalid type, expected string but got number (+1 more)`. A request failed if Mokapi
answered it with its own error, for example because no endpoint matches or the request body is
invalid (`500 Internal Server Error`), or if an event handler threw an error. The reason of a handler
error starts with `Script error:`, also if the client got a `200`. A `404` or `500` that your script,
an example or an override returns on purpose has the color of its status but no reason. The
[overview](/docs/get-started/dashboard.md#what-counts-as-a-problem) counts problems the same way.

A stream that is still open, for example a [notification feed](/docs/http/streaming-responses.md#notification-feeds),
shows `open` instead of a duration. Its events appear in the details while the stream is open.

Requests for a streamed response (`text/event-stream`, `application/jsonl`, `application/x-ndjson`
or `application/json-seq`) get the `stream` label. The [Streaming](#streaming) sub tab lists only
these requests.

In a narrow window, the log hides columns to keep the path readable, and on a phone the time moves
below the path. Until the first request arrives, the log shows **No requests yet** and, if the
specification has a suitable `GET` operation, a `curl` command that calls it. If the log can't be
loaded, it shows the reason and a **Try again** button.

You find the log in these places:

- the **Requests** sub tab of an API view
- `/dashboard/http/log/:service`, the log of one API, for example `/dashboard/http/log/Petstore`
- `/dashboard/http/log`, the log of all HTTP APIs, which is also part of the HTTP page

The log in the path view shows only the requests of the selected method. A click on one of its rows opens the
**Requests** sub tab with the request on the right and the log on the left, filtered by the path and its method (chip
`Path: POST /pet`). Click the x of the chip to see the requests of the whole API. Back, `Escape` and the button
`← /pet` above the request lead back to the path. See [Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service)
for the details and for narrow windows.

In the Requests sub tab, click the icon **Open as tab** beside **Pause** to open the log of this API in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Requests" for the log of all APIs and
"`<service>` requests" for one API.

<img src="/docs/http/dashboard-request-log.png" width="700" alt="The Requests sub tab of an HTTP API with the request log on the left, the reason below a failed request, and the details of that failed request on the right" />

### Request details

Click a row to show the request on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is
highlighted. With the request beside it, the log has less room and hides the duration column, and the
status shows only its code.

The top of the details shows the method and the full URL, followed by a line with status, duration,
response size, time and client IP. Below it you see why the response looks the way it does:

- A failed request has a box with status and reason. For a validation error, the box only says how many
  there are, for example `2 validation errors in the request body`.
- Any other request has a sentence built from its [trace](#trace), for example
  `petstore.ts set the status 400.` or
  `Data generated from the schema, then changed by petstore.ts.` Without a trace there's no sentence.

Then follow links to the matched operation (method and path template, for example
`GET /pet/{petId}`, linking to the path view of that method) and the API. A request that matches no operation
says so and links to all paths of the API. If an [override](#override-an-operation) changed the
request, an **Override** field shows the status code and the delay, for example `503 after 500 ms`.
If the override wasn't applied because a handler started a stream, the field reads
`not applied: a handler started a stream`. A request for a deprecated operation shows a warning.

The rest of the panel has up to five sub tabs:

| Sub tab  | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Response | Status and body of the response                                                  |
| Request  | The parameters (except headers) and the body of the request                      |
| Headers  | The request headers and the response headers                                     |
| Trace    | How Mokapi built the response, see [Trace](#trace). Only shown if Mokapi recorded a trace. |
| Errors   | The [validation errors](/docs/get-started/dashboard.md#validation-errors) with their number, one table for each invalid parameter or body. Only shown if the request or response failed validation. |

A request with validation errors opens on **Errors**. Any other request opens on **Response**, or on
**Request** if Mokapi rejected it and it has a body. Once you pick a sub tab, the log keeps it for the next requests you
select.

Click **Full details** to show the request in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row.

The full view is one page without sub tabs. Its header shows the URL and the time, the matched operation
and the API (or the webhook and its script), the status, size, duration and client IP, and an **Override**,
**Error** or deprecation field if there is one. Validation errors have no **Error** field. Their tables follow
directly below the header, under their number as the title. Below, the sections **Trace** (only if Mokapi recorded a trace), **Request** and
**Response** follow one below the other, see [Trace](#trace). A streamed response has a **Body** section for its events
below the **Response** section.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the requests of
the current page. The buttons are disabled at the first and last request of the page. Press
`Escape` to close the request and show the overview again. The keys are ignored while you type in an input or
a dialog is open.

The selected request is part of the address (`?request=<id>`). After a reload, the panel opens
again, and you can copy the address to share the request with a colleague. Mokapi only keeps
a limited number of requests in memory (see the [event store size](/docs/configuration/static/cli-flags#event-store-default-size)).
If Mokapi has dropped the request, the panel shows "HTTP request not found".

In a window with little room (less than 760 px right of the sidebar), the request is shown in the full width and the button
back above it is called **Requests**, or `← /pet` while the log is filtered by a path. The [Streaming](#streaming) and
[Webhooks](#webhooks) logs work the same way. The log of all APIs (`/dashboard/http/log`) and the page that **Open as tab**
leads to still show the request in the [detail panel](/docs/get-started/dashboard.md#detail-panel) at the edge of the view.

<img src="/docs/http/dashboard-request-log-panel.png" width="700" alt="The request log with the detail panel of a failed request open, with status and reason above the sub tabs" />

### Trace

The **Trace** shows how Mokapi came to the response of a request, step by step. Use it when a
response isn't what you expected: which status Mokapi chose, why it picked a content type, where the
data came from and what your [Mokapi Scripts](/docs/http/scripting.md#see-it-in-the-dashboard) changed.
Mokapi records a trace for every request to an OpenAPI mock, including failed ones. It has no
setting to turn it off. Requests without a matching operation and [webhook calls](#webhooks) have no
trace.

The steps appear in the order Mokapi runs them:

| Step         | Content                                                                           |
|--------------|-----------------------------------------------------------------------------------|
| Operation    | Method and path of the matched operation, with its `operationId` if set. A link opens the path view. |
| Request      | `valid` with a summary of the request (the values of path and query parameters, the number of header and cookie parameters, and the content type of the body), or `invalid:` with the error. For validation errors it only shows their number. |
| Status       | The status code and why Mokapi chose it: the first 2xx response in the specification, or `default` if there is none |
| Content type | The chosen type and why: the `Accept` header and the entry it matched, no `Accept` header, or a random type of a range such as `application/*`, if the schema is a string or the range doesn't include `application/json` |
| Data         | Where the data came from: a named example (`random, 1 of N`), an example, generated from the schema or no content defined. For an array, the number of items. |
| Handler      | One step for each event handler that Mokapi called, in call order                 |
| Override     | The [override](#override-an-operation) of the operation: the status code and delay it sets, and what it changed in the response |
| Response     | The response of the specification that Mokapi used after the handlers and the override, where the content type came from (the `Content-Type` header or negotiated) and where the body came from (data, set by a script, a stream or no body) |

A trace can be shorter. A request that is invalid ends the trace at the Request step.

A handler step shows the file of the script, its `name` tag if you set one, and the duration in
milliseconds. It also tells you if the handler started a stream or stopped propagation. Below it, the
handler lists what it changed in the response:

| Change                | Example                                           |
|-----------------------|---------------------------------------------------|
| `statusCode`          | `statusCode 200 → 404`                            |
| `headers.<name>`      | `headers.X-Request-Id + "abc"`                    |
| `body`                | `body set "..."`                                  |
| `data` by JSON path   | `data.items[0].name "Bob" → "Alice"`              |

How much of this you see depends on the space. The detail panel of the request log lists `statusCode`
and header changes. It collapses all changes of `body` and `data` into one line without values, for
example `data: 8 changes`, `data replaced`, `body changed` or `body set`. That keeps a handler step short,
even if the handler changed a large object.

The Trace section of the full view shows a handler with changes as a diff. It compares the response before
and after the handler and highlights the changed lines. "Before" is the response after the previous
handler. For the first handler, it is the response Mokapi built before any handler ran. Runs of four or
more unchanged lines are collapsed.

Arrays are compared by index. If the type of `data` changes at the root, the trace shows
`data replaced`. Mokapi records at most 50 changes for a handler, followed by `… and N more`. Each old or
new value is cut to 100 characters.

If a handler changed something but Mokapi didn't record it (you set [`track`](/docs/javascript-api/mokapi/eventhandler/eventargs.md)
to `false`), the full view lists its changes by path instead of showing the diff.

A handler that changed nothing shows `no changes`. This is the quickest way to
see that a handler ran but its condition didn't match. If Mokapi recorded the handler (it
changed something, wrote a log entry or you enabled [`track`](/docs/javascript-api/mokapi/eventhandler/eventargs.md)),
the step also lists its log entries, and **Show request/response** expands the request and response.

Two or more handlers in a row that did nothing at all (no changes, no log entries, no error, no stream
and no stopped propagation) show as one row, for example `6-14 Handler 9 without changes`. Click
**Show** to list them with their own step numbers, and **Hide** to collapse the row again.

If a step fails, the trace ends with that step. The step shows the error and, for a failed request,
the status code the client got:

```
1  Operation     GET /pet/{petId} · operationId getPetById
2  Request       invalid: 1 validation error  → 500
```

The Override step appears whenever the operation of the request has an override, between the last
handler and the Response step. It shows the status code and the delay that the override sets, for
example `503 after 2000 ms`, `503` or `after 2000 ms`. Below it, the step lists what the override changed
in the response after the last handler (or in the response Mokapi built, if no handler ran). It follows
the same rules and the same display as a handler step, including the diff in the full view. An override
with only a delay shows `after 2000 ms · no changes`.

Three cases look different:

- If a handler started a stream, Mokapi doesn't apply the override. The step shows
  `not applied: a handler started a stream` and no changes.
- If Mokapi can't build the response (for example, the status code is no longer defined after a reload),
  the trace ends with the Override step and the error, for example
  `no response defined for status 503 → 500`. The Response step doesn't carry this error.
- If the client closes the connection during the delay, the trace ends with the Override step, for example
  `503 · request ended after 800 of 2000 ms`.

```
6  Handler       pets.js · 2 ms · statusCode 200 → 404
7  Override      503 after 2000 ms · statusCode 404 → 503 · data replaced
8  Response      503 · spec response "503" · body from data
```

Mokapi compares the response of a handler on a preview of the data. If `data` or `body` is larger
than 256 KB, a change beyond the first 256 KB isn't detected, and a handler step can show
`no changes` although it changed the end of a large body.

<img src="/docs/http/dashboard-request-trace.png" width="700" alt="The Trace of a request with the steps from the operation to the response and the changes of an event handler" />

### Filter requests

Click **Only failed** above the table to see just the [failed requests](#request-log). The number
on the button counts them and respects your other filters. If there are none, the log shows
**Nothing failed** and a **Show all requests** button. The Streaming log has no such button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters that aren't active yet:

| Field           | Description                                                                 |
|-----------------|-----------------------------------------------------------------------------|
| API Name        | Only in the log of all APIs. Select one or more APIs.                       |
| Method          | One or more HTTP methods                                                    |
| URL             | A regular expression matched against the request URL                        |
| Request Header  | Header name and value, both required, see below                             |
| Status Code     | One or more status codes, see below                                         |
| Response Header | Header name and value, both required, see below                             |
| Client IP       | One or more client addresses, see below                                     |

The Status Code field accepts:

| Syntax    | Meaning                          |
|-----------|----------------------------------|
| `200,404` | Several status codes             |
| `!501`    | Every status code except 501     |
| `200-300` | A range of status codes          |
| `4xx`     | A status class, here all client errors |

The Client IP field accepts a comma-separated list (`192.168.0.1,10.0.0.1`), a negation with `!`
(`!127.0.0.1`) and CIDR notation (`192.168.0.0/24`). The popover shows this help text next to
the field.

In both fields, a request has to match one of the entries without `!` (if there are any) and none of
the entries with `!`. For example, `2xx,!201` finds all 2xx responses except 201.

Header names are case-insensitive, so `content-type` finds `Content-Type`. The value must be the
whole header value with the same case: `application/json` finds `Content-Type: application/json`,
but `json` or `Application/JSON` finds nothing. If you add several headers, a request must match
all of them.

If no request matches, click **Clear filter** to remove all filters, including **Only failed**.
Mokapi saves the filters and **Only failed** in the browser, separately for each API, path and
method, and restores them after a reload.

<img src="/docs/http/dashboard-request-log-filter.png" width="700" alt="The request log with a URL filter chip and the open Status Code popover" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a request without new ones pushing it down the table.
Click **Resume** to reload it at once.

## Streaming

If an operation of the API has a streaming media type in one of its responses
(`text/event-stream`, `application/jsonl`, `application/x-ndjson` or `application/json-seq`), the API
view gets a **Streaming** sub tab between **Requests** and **Servers**. **Recent Streams** lists the
requests that Mokapi answered with a [streamed response](/docs/http/streaming-responses.md), newest
first:

| Column   | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Time     | When the request arrived                                                         |
| Stream   | The HTTP method and the request URL on the first line. Below it the format (`SSE`, `JSONL` or `JSON-seq`, `application/x-ndjson` is shown as `JSONL`), the number of events Mokapi sent in the stream and `open` while a [notification feed](/docs/http/streaming-responses.md#notification-feeds) is open. A failed stream shows its reason instead. |
| Status   | The status code of the response                                                  |
| Duration | The duration of the stream, only if the log has room for it. An open feed has none yet. |

The number of events is the full count, also for events that Mokapi no longer keeps. The request details list the
events of the stream, newest first, in pages. If Mokapi dropped the oldest ones, the list shows a line like
`1200 events sent, the oldest 1170 are no longer kept`. See
[Keeping messages](/docs/http/streaming-responses.md#keeping-messages).

A select above the events switches between **Newest first** (default) and **Oldest first**. The browser remembers the
choice like the page size, and switching goes back to page 1.

Filters, **Pause** and paging work like in the [request log](#request-log). Click a row to show the
[request details](#request-details) on the right, which list the events of the stream and the size of the stream.
Until the first stream arrives, the log shows **No streams yet**, and
the webhook calls show **No calls yet**. If a log can't be loaded, it shows the reason and **Try again**.

Click the icon **Open as tab** beside **Pause** to open the streams of this API in their own dashboard tab. The tab is
labelled "`<service>` streams" and the breadcrumb reads **HTTP**, the name of the API and
**Streaming**.

<img src="/docs/http/dashboard-streaming.png" width="700" alt="The Streaming sub tab of the Petstore API with the stream of the order feed on the left and its events on the right" />

## Find and open endpoints

If you mock many APIs, use the filter at the top of the sidebar. It matches the API name, the
path of an endpoint, the HTTP method (for example `delete`) and the tag. Each API shows at most
6 matching endpoints, followed by "N more in `<API>`" which opens the API.

A click on an endpoint in the sidebar replaces the active tab. A click on a path in the
[Paths list](#paths-list) shows it in the current tab. Use Ctrl+click, Cmd+click or middle click
to open the endpoint in a new tab, for example to compare two endpoints. The tab title starts
with the HTTP method. Click the star beside the title of the path or in the tab to pin the endpoint, so it's
always one click away in the **Pinned** section of the sidebar.

<img src="/docs/http/dashboard-endpoint-pinned.png" width="700" alt="An HTTP endpoint tab with the method badge and the pinned star beside the title, and the Pinned section in the sidebar" />

### Group endpoints by tag

The Paths list has a switch **A-Z** / **By tag**. By tag groups the paths under the tags
of your OpenAPI specification. Hover over a heading to read the description of the tag. A path with
operations in several tags is listed in each of them. Paths without a tag are listed under "Untagged".
**Tags** opens a checkbox per tag to show only some of them, and the chosen tags appear as a chip below
the field. If they leave no path, the list says `No match for the selected tags`. Mokapi remembers
the grouping and the tags for each API.

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
