---
title: Using Mokapi Dashboard
description: Mokapi provides you a dashboard where you can view your mock APIs or analyze traffic like an HTTP request/response.
---
# Using Mokapi Dashboard

The dashboard shows the APIs Mokapi mocks and the traffic they handle: HTTP requests, Kafka,
MQTT and WebSocket messages, mails, LDAP requests and the runs of your jobs. You can also generate example data
from a schema and validate data against your specification.

The dashboard is available on port 8080 by default. Open `http://localhost:8080` from your browser.
To change the port, see [Dashboard Configuration](/docs/configuration/dashboard.md).

<img src="/docs/get-started/dashboard-overview-mock-api.png" width="700" alt="The dashboard overview with the list of failed requests and messages, their reasons and a tile per protocol" />

## Layout

The dashboard has four areas: the header, the activity bar on the left, the sidebar next to it
and the tab bar with the open view.

The header contains the Mokapi logo, the links to the dashboard and the documentation, a link
to star Mokapi on GitHub, the version, the documentation search and the theme switch.

### Activity bar

The icons of the activity bar open the main areas:

| Icon     | Description                                                                         |
|----------|-------------------------------------------------------------------------------------|
| Services | Shows the sidebar. Click it again to collapse or expand the sidebar.                |
| Search   | Opens the [Search](#search) as a tab, or shows it if it's open already. Shown only if search is enabled, not in the demo. |
| Jobs     | Opens the scheduled jobs as a tab. Always shown.                                    |
| Timeline | Opens the Timeline as a tab. Always shown. See [Timeline](#timeline).               |
| Configs  | Opens the configuration files as a tab. Always shown. See [Configs](#configs).      |
| Faker    | Opens the Faker explorer as a tab, with the tree, a "Try it" card and the node details. Shown only in the live dashboard, not in the demo. |
| Playground | Opens the script playground as a tab, see [Playground](#playground). Needs [`--api-playground`](/docs/configuration/static/cli-flags#api-playground) to run scripts. |
| System   | At the bottom, apart from the others. Opens the memory and the startup values as a tab, see [System](#system). Always shown. |

Press `/` anywhere in the dashboard to open the [Search](#search) tab and focus its input. The sidebar
keeps showing the services. If it's collapsed, it stays collapsed, and in a narrow window `/` and the
Search icon close the sidebar overlay.

### Sidebar

The sidebar lists everything Mokapi serves. From top to bottom it contains:

- a filter field (see [Filter the sidebar](#filter-the-sidebar))
- **Overview**, the start page that lists what failed and why (see [Overview](#overview))
- **Pinned**, your pinned views (see [Pinned](#pinned))
- one group per protocol that has at least one service, in the order HTTP, Kafka, MQTT,
  WebSocket, Mail and LDAP

Each group lists its services alphabetically with the number of requests or messages. For HTTP and
WebSocket services, a red number such as `4 failed` shows how many requests or messages failed. It
isn't shown while the number is 0, and the other protocols don't have it. Click a service to open
its view.

Click the group heading to open the page of the protocol with its metrics, services and log.
The chevron next to the heading collapses or expands the group.

### Overview

The overview answers what failed and why. The heading counts the problems, for example "3 problems",
and shows **Uptime** and **Memory** on the same line. Both lead to the [System](#system) view. Below
the heading are one tile per protocol and the list of problems.

#### Protocol tiles

There is one tile per active protocol, and a **Job runs** tile once a job has run. It shows the number
of requests, messages or mails, the failed events and the last activity. The failed number counts the
events in the list, while the total counts since the start and leaves out some rejections, such as a
rejected Kafka message. A tile can therefore show `0` and `3 failed`.

Click a tile to open the page of that protocol with its metrics, services and log. The **Job runs**
tile opens the Jobs page. Ctrl+click, Cmd+click or middle click opens a page in a new tab, as
described in [Tabs](#tabs).

#### What counts as a problem

A problem is something that Mokapi rejected, or that failed in Mokapi, in a script or on the way to a
receiver:

| Protocol  | Listed                                                                                       |
|-----------|----------------------------------------------------------------------------------------------|
| HTTP      | Requests that Mokapi answers with its own error, for example no matching endpoint or an invalid request. Outgoing calls that fail: a [`mokapi/http`](/docs/javascript-api/mokapi-http/get.md) request without a response, and a webhook that can't be delivered or gets a response that doesn't match the specification. |
| Kafka     | [Rejected messages](/docs/kafka/dashboard.md#rejected-messages)                               |
| MQTT      | [Rejected messages](/docs/mqtt/dashboard.md#rejected-messages), rejected connects and connections that Mokapi closed |
| WebSocket | Messages that don't match the specification                                                  |
| Mail      | Rejected mails and logins over SMTP                                                          |
| LDAP      | Requests that end with an error status                                                       |
| Jobs      | Runs with the status **Error**, see [Runs tab](#runs-tab)                                    |

An event whose handler threw an error is a problem too, also if the client got a normal response.

A status that you return on purpose is not a problem. If a script or an example answers with `404` or
`500`, it isn't listed, and neither is an LDAP status that a script sets. The LDAP answers
`noSuchObject`, `compareFalse` and `compareTrue` are regular answers of a directory and aren't
listed either.

#### Problems

Each row shows the method or protocol, what was requested and, below it, the status and the reason.
**Service** is the API or job, **Times** how often it happened and **Last** the time of the latest
one. Events with the same service, endpoint or topic, status and reason share a row. A reason that
contains a value, such as the URL of an unknown endpoint, gives each value its own row. For a validation
error, the row shows the [first violation](#validation-errors) and how many more there are.

The row with the latest event comes first. The list shows 5 rows, **Show all 9 problems** shows the
rest. It only contains events that Mokapi still keeps, 100 per API by default, see
[`--event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size). It
groups at most the latest 1000 failed events.

Click a row to open its details in the [detail panel](#detail-panel). The
panel shows the status, the reason, the service, the key of a Kafka message, the time, the duration
and the request body or message value, if there are any. A validation error also has the
[table of violations](#validation-errors). If a problem happened more than once, click
one of the times to see that event. **Full details** opens the full view, which a rejected mail
doesn't have. Ctrl+click, Cmd+click or middle click on the title of a row opens the full view in a
new tab. The arrow keys up and down select another row and `Escape` closes the panel. If the panel
covers the view, the button back is called **Problems**. The selected
event is part of the address (`?event=<id>`), so you can share it.

Without problems, the heading is "No problems", or "Waiting for traffic" before the first request,
message or job run. If Mokapi has counted HTTP or WebSocket errors whose events it no longer keeps,
the page says "Older errors are no longer kept." Without any API it shows "No service available".

### Tabs

Every tab is a page of the dashboard, so the URL in the address bar always shows the active tab.
You can copy it, bookmark it or share it. The title of an HTTP endpoint tab starts with the
method.

How a click opens a view depends on how you click:

| Action                                    | Result                                                                  |
|-------------------------------------------|-------------------------------------------------------------------------|
| Click                                     | Activates the tab if the target is already open, otherwise replaces the active tab |
| Ctrl+click, Cmd+click or middle click     | Always opens a new tab, even if the target is already open              |
| Middle click on a tab or click on x       | Closes the tab                                                          |

This applies to the sidebar, the activity bar, pinned entries and to links and table rows
inside a view. The entries in the list of a service are an exception: a click on a path, topic or
mailbox shows it in the current tab, also if another tab shows the same entry, so you can go
through the entries without the tab changing. Ctrl+click, Cmd+click and middle click on an
entry still open a new tab, see [Service view](#service-view). The same goes for the rows of the logs of a service: a click
selects the row and shows the request, message or mail on the right side of the view, see
[Logs of a service](#logs-of-a-service). The rows of the [problems list](#problems), the
log of all services of a protocol and the logs of a Kafka group or client select the row too and show its
details in the [detail panel](#detail-panel). The runs of the [Jobs](#jobs) page work like the logs of a service.

The dashboard keeps at most 10 tabs. If you open another tab, or the tab doesn't fit into the
row, Mokapi closes the tab you used least recently. Resizing the window never closes a tab. If
the window is too narrow, the tabs that don't fit move into a **+N** menu at the end of the bar,
and the active tab stays visible.

Mokapi saves your open tabs in the browser and restores them after a reload. Each browser window
keeps its own tabs. If you open the dashboard with its start URL (`/dashboard`, which is what
`mokapi` opens), Mokapi restores the saved tabs and shows the tab that was active last time. It
adds no tab, and the address bar shows the address of that tab. If there are no saved tabs, the
Overview opens. Any other URL, for example from a link or a bookmark, opens as an additional tab,
or activates its tab if it's already open. The browser's back and forward buttons work as usual.
Because a click replaces the active tab, back shows the previous view in the active tab.

Switching to a tab loads its view again, so data is fetched again and the scroll position starts
at the top. If both tabs show the same service, the service view stays as it is, with the filter,
the scroll position and the focus of its list, and only the selected entry loads again.

### Pinned

Pin the views you need often. Click the star in a tab to pin or unpin it. The view of a path, a
topic or a channel has a star beside its title as a shortcut.

Pinned views appear in the **Pinned** section of the sidebar and behave like any other sidebar
entry, including Ctrl/Cmd+click and middle click. If the target no longer exists, for example
because the API was removed from your configuration, the entry stays in the list but is greyed
out. Use its remove button to delete it.

Pinned views are saved in the browser and restored after a reload.

### Narrow windows

In windows narrower than 768 px, the sidebar starts collapsed. Click the Services icon to open
it as an overlay on top of the view. Clicking an entry opens it and closes the overlay. Mokapi
remembers whether the sidebar and each protocol group is collapsed or expanded.

### Service view

A service opens in two sides. The left side has the header with the type, the name and **Export**, the
sub tabs and the list of the selected sub tab. The right side shows the selected entry, or the
[overview](#overview-of-a-service) while nothing is selected.

| Service            | List on the left | On the right        |
|--------------------|------------------|---------------------|
| HTTP               | Paths            | The path with its methods |
| HTTP               | Webhooks         | The webhook, or the calls of all webhooks |
| Kafka, MQTT        | Topics           | The topic           |
| WebSocket          | Channels         | The channel         |
| Mail               | Mailboxes        | The mailbox         |
| HTTP               | Requests, Streaming | The request      |
| Kafka, MQTT, WebSocket | Messages     | The message         |
| Mail               | Mails            | The mail            |
| LDAP               | Requests         | The request         |

The logs are lists too, see [Logs of a service](#logs-of-a-service). The other sub tabs (**Groups**,
**Clients**, **Servers**, **Rules**, **Settings**, **Configs**) show their content in the full width below the header and the
sub tabs. LDAP has no list of entries. Its view starts with the **Requests** log and shows the overview on the right while no
request is selected.

Above the list, a text filter, the tag filter and the grouping help you find an entry, see
[Filter a list](#filter-a-list) and [Group by tag](#group-by-tag).

Click an entry to show it on the right. The list doesn't move: its text filter, its scroll position
and its focus stay. Each entry you open is a step in the browser history, so Back and Forward go
through the entries you looked at. A direct link, for example from a bookmark or a pinned view, opens
the service with the entry marked in the list and scrolled into view. If the entry doesn't exist
(any more), the right side says so and the list keeps working.

Each entry is one line with its name, `2 failed` in red if it has failed requests or messages, and the
number of requests, messages or mails. A paths list shows no method badges, because the path on the
right shows its methods. A path whose operations are all deprecated is muted and struck through. A long
name breaks after `/` or `.` and isn't cut off. Hover over an entry to see its summary. A webhook has
only its name, because Mokapi counts no calls per webhook.

| List      | Shows                                              |
|-----------|----------------------------------------------------|
| Paths     | Name, failed requests, requests                    |
| Webhooks  | Name                                               |
| Topics    | Name, messages                                     |
| Channels  | Name, failed messages, messages                    |
| Mailboxes | Name, mails                                        |

The sub tab row scrolls sideways if the left side is too narrow, and fades at the edge where it is cut
off. The active sub tab scrolls into view. The selected sub tab is part of the address (`#tab-<id>`).
Click one, or move between them with the arrow keys left and right. **Home** selects the first and
**End** the last sub tab. The first sub tab of HTTP, Kafka, MQTT, WebSocket and Mail shows the number of
its entries.

The topic and the channel view have sub tabs of their own, for example **Messages** and **Partitions**.
If you open the next topic, it shows the same sub tab if it has it, otherwise its first one.

#### Keyboard

Press `Tab` to move into the list. The focus stops at the selected entry, or at the first one. While
the focus is in the list, the arrow keys up and down move it to the entry above or below, and `Enter`
opens the entry. Anywhere else the arrow keys don't act on the list, so they don't collide with the
keys of a log.

#### Overview of a service

The right side shows the overview while nothing is selected. Click the name of the service in the
header to show it again. It has no address of its own and adds no step to the history. It contains:

- the description, the version and the contact from the specification
- the errors of the specification, if there are any (HTTP)
- **Failed last**, the last 5 failed requests, messages or mails with time, what was requested, the
  reason and the status

A click on a failure opens the log of the service on the left and the failure on the right, see
[Logs of a service](#logs-of-a-service).
For HTTP, **Failed last** lists failed requests and leaves out webhook calls. Without a failure it says
`Nothing failed.`, and `No requests yet.` (`No messages yet.`, `No mails yet.`) if the service has had
no traffic. The list reloads like the logs, see [Auto refresh](#auto-refresh).

#### Logs of a service

The logs of a service (**Requests**, **Streaming** and **Webhooks** of an HTTP API, **Messages** of Kafka, MQTT and
WebSocket, **Mails**, and the **Requests** of LDAP) work like the lists. The log is on the left, the selected request,
message or mail is on the right with the content of the [detail panel](#detail-panel). **Newer**, **Older** and **Full details**
are above it. The log itself has the filters, **Pause** and paging as described on the page of the protocol.

| Action                         | Result                                                                                  |
|--------------------------------|-----------------------------------------------------------------------------------------|
| Click a row                    | Shows it on the right and marks the row. It replaces the step in the history, so Back doesn't go through every row you looked at |
| Up, Down, **Newer**, **Older** | Select the row above or below. The keys act only while a row is selected, and are ignored while you type in an input or a dialog is open |
| `Escape`                       | Closes the request and shows the overview again. An open filter popover closes first    |
| Name of the service            | Closes the request and shows the overview. The log stays on the left                    |
| **Open as tab** (the icon beside **Pause**) | Opens the log of the service as a page of its own, with the detail panel docked at the edge of the view |

The path, topic, channel and webhook view have a log of their own. A click on a row of it opens the log of the whole service on
the left, filtered by that entry, and the request on the right. The filter is a chip above the rows that you can only remove:

| Entry                | Chip                       |
|----------------------|----------------------------|
| A path               | `Path: POST /pet`, with the method that the path view shows |
| A webhook            | `Webhook: POST newUser`    |
| A Kafka or MQTT topic | `Topic: orders`           |
| A WebSocket channel  | `Path: /chats/general`     |

The log on the left uses the filters of the log in the entry, so **Only failed** stays on. If you were on page 3 of the log in the
entry, the log on the left shows page 3 too.

To go back to the entry, click the button above the request (for example `← /pet`), press `Escape` or use the Back button of the
browser. The entry is shown with its scroll position and the focus on the row you clicked. Click the x of the chip to see the
whole log instead. The request and the other filters stay. `Escape` then closes the request and shows the overview, and Back
leads to the entry.

The calls of all webhooks work the same way: a click on a call shows it on the right and the calls on the left. The mails of a
mailbox are an exception. A click on one opens its full view.

#### Little room

Where the area right of the sidebar is narrower than 760 px (a window below about 1100 px with the
sidebar open), the service shows one side at a time. The list is shown first. A click on an entry shows
it in the full width, with a button above its title that is named like the sub tab, for example
**Paths**. It leads back to the list with its filter and scroll position. The link **Overview** above
the list shows the overview in the full width. In the **Webhooks** sub tab, the link **Calls** does
the same for the calls of all webhooks. From 760 px both sides are shown. The left side takes 38 %
of the room, at least 320 px and at most 520 px.

In a log, a click on a row shows the request in the full width as well. The button above it is named like the
sub tab (**Requests**, **Messages**, **Mails**), or like the entry (`← /pet`) while the log is filtered by one. Up and down still
select the next row, `Escape` shows the log again.

### Sub tabs and tables

A service view has sub tabs, for example **Topics** and **Messages**, see [Service view](#service-view).

The tables on the protocol pages show `never` in the **Last** column if there was no request or message
yet. The width of the view decides which columns a table shows, not the width of the window. Below
480 px the **Last** column goes. If the [detail panel](#detail-panel) takes room beside a log, the log
hides columns the same way.

### Detail panel

Click a row of a log to open its details in the detail panel. The panel is docked at the right edge of
the view, 440 px wide and as high as the view. It has its own scroll bar, so the log stays beside it and
keeps its scroll position and the selected row. The panel is used by the
[problems list](#problems), the log of all services of a protocol,
the logs of a Kafka group or client and the pages that **Open as tab** leads to. The logs of a service and the
[runs of the Jobs page](#a-run) show the same kind of content on the right side of the page instead.

| Control           | Description                                                                              |
|-------------------|------------------------------------------------------------------------------------------|
| Newer, Older      | Select the row above or below on the current page. The buttons are disabled at the first and last row. The problems list has no such buttons. |
| Up, Down          | The arrow keys select the row above or below, also in the problems list                                                                |
| Full details      | Opens the full view of the row, if it has one                                            |
| Close, `Escape`   | Closes the panel                                                                         |

The keys are ignored while you type in an input or a dialog is open.

If Mokapi can't load an event, the panel and the full view show for example "Kafka message could not be loaded"
with the reason and a **Try again** button, above the last data if there is any.

A log hides columns to keep the main text readable while the panel takes room beside it, see
[Sub tabs and tables](#sub-tabs-and-tables). The reason of a failure and the time stay visible.

If there are less than 860 px for the list and the panel together, for example in a narrow window, the panel
covers the whole view. The close button then becomes a button named like the list, for example **Requests**,
**Messages** or **Problems**. Click it or press `Escape` to get back to the log, at the scroll position and
the row where you left it. The tab bar and the sidebar stay as they are.

Only one panel is open per view. If a view has two logs, for example a Kafka client with its messages and
its requests, selecting a row in one log closes the panel of the other. The panel belongs to its view: if you
switch to another sub tab, tab or view, it closes. The address holds the selected row (for example
`?request=<id>`), so a reload or a shared link opens the panel again.

### Validation errors

If a request or message doesn't match its schema, the dashboard lists each violation in a table:

| Column  | Content                                                                                              |
|---------|------------------------------------------------------------------------------------------------------|
| Path    | Where the value is, as a JSON Pointer such as `/items/2/price`. `/` with `whole document` is the whole body, `whole value` a whole parameter, key or header, and `none` an error without a position, such as malformed JSON. |
| Error   | What is wrong                                                                                        |
| Keyword | The violated schema keyword, such as `type` or `required`. In a narrow panel it moves below the message. |

The reasons of `oneOf`, `anyOf` and `allOf` are indented rows below their violation. A heading such as
**Request body** or **Query parameter limit** says what was checked. An event keeps the first 20 violations,
also for the reasons of one violation, and the table says how many more there are.
If there is only one error and it has no position, the box above the table shows its message instead of a
number.

The same table appears in the detail panel and full view of an HTTP request and of a Kafka, MQTT or WebSocket
message, and in the [validator](#validate-data). Logs, **Failed last**, the [Timeline](#timeline) and the
[search](#search) show only the first violation and the number of the others, for example
`/items/2/price: invalid type, expected number but got string (+1 more)`. WebSocket names the message id in
front and shows no number.

### Detail views

The views below a service, such as a topic, a consumer group, a client, a message, a request or a mailbox,
share one layout. The header starts with what it is (for example **Topic** or **Group Name**), its name and
the badge of the protocol. Below it, a row of facts shows labels with their values, for example the cluster,
the state and the address. The description from the specification follows if there is one. The rest of the
view is split into sections such as **Members**, **Value** or **Headers**. A topic or channel has sub tabs
instead, and a client has its logs. If the object doesn't exist any more, the view says so, for example
`Kafka topic "orders" not found`. For an event, it adds that Mokapi keeps only the latest events.

## Find things

The sidebar filter, the search and the grouping of lists help you find a service, an
endpoint or an event.

### Filter the sidebar

Type in the filter field to find a service, an endpoint, a topic, a channel or a mailbox. The
filter ignores case and matches:

- the service name
- the path, topic, channel or mailbox name
- the HTTP method, for example `post`
- the tag

The sidebar then shows the matches grouped by service, with a summary such as "5 matches in 2
services". For each service it lists at most 6 items. If there are more, the entry "N more in
`<service>`" opens the service view. Use the clear button or press `Escape` to empty the filter.

### Search

The search finds what you defined (services, HTTP paths and operations, Kafka and MQTT topics,
WebSocket channels, mailboxes and LDAP entries), your configuration files and the events Mokapi
recorded, such as HTTP requests or Kafka messages. Open it with the Search icon or the `/` key. It
opens as a tab with the focus in the input. If a Search tab is open already, Mokapi shows that one.

Search is enabled by default. If you turn it off with `api.search.enabled: false` (CLI flag
`--no-api-search-enabled`, see [`--api-search-enabled`](/docs/configuration/static/cli-flags#api-search-enabled)),
the Search icon is hidden. It's also hidden in the demo dashboard.

<img src="/docs/get-started/dashboard-search.png" width="700" alt="The Search tab with the failed requests on the left and the selected request with its error on the right" />

The results are on the left, the selected result is on the right. Mokapi searches one second after
your last key press if the text has at least 3 characters. Press `Enter` to search immediately. The
`x` in the input clears the text. The button **Search again** (the circular arrow) next to it runs
the same search again. It's there as soon as the text can be searched, also if nothing was found.

#### Results

The chips **All**, **Recorded**, **Defined** and **Files** show how many results each group has. A chip
without results is disabled.

| Group    | Contains                                                                                 |
|----------|------------------------------------------------------------------------------------------|
| Recorded | Events: requests, messages, mails, LDAP requests, job runs and log entries of Mokapi and your scripts, newest first |
| Defined  | Services, HTTP paths and operations, topics, channels, mailboxes and LDAP entries        |
| Files    | Configuration files                                                                      |

An HTTP request is one entry in **Recorded**. The log lines that only repeat it, such as
`processing HTTP request GET ...` or `HTTP request failed with status code 500: ...`, are written to
the terminal but not recorded, because the request has the same information: its method, URL, status
and error. A search finds a failed request by the text of its error, also if a script handler threw
it. `console.log` of your scripts and warnings of Mokapi stay in **Recorded**, and so do the lines of
other protocols, for example each received mail. A secured operation without matching credentials has
a second entry, `security requirement skipped`.

**All** lists the first 6 results of each group. **Show all N** next to a group selects its chip. A
chip lists its results 20 at a time, **Load more** appends the next 20. The select **Protocol** shows
only the results of one protocol. The numbers of the chips follow the text and the protocol. With a
protocol selected, files, job runs and log entries without a protocol disappear, and the chip
**Files** is disabled.

Each result has two lines. The first shows a badge with the HTTP method or the protocol (`API` for a
service, `File`, `Job` or `Log`), the title and, for an event, its status. The second shows the time,
the service and the matched text. If an event failed, the reason takes its place, in the color of
the failure. The title of a request is its path and query, and the tooltip shows the whole URL.

An HTTP operation is listed once, however many responses the specification documents. A
documented `404` isn't a status, only recorded events have one. A path is listed besides its
operations, with the badge `HTTP`.

#### The selected result

Click a result to show it on the right. The list stays, so you can look at the next one. The right
side shows the view that the dashboard has for the result:

| Result                                          | Shown                                                       |
|-------------------------------------------------|-------------------------------------------------------------|
| Event                                           | The [detail panel](#detail-panel) of its log                |
| HTTP path or operation                          | The path view. The method buttons change the selected result |
| Kafka or MQTT topic, WebSocket channel, mailbox | The view of the entry                                       |
| LDAP entry                                      | Its attributes. Mokapi shows the value of `userPassword` as `********` |
| Service                                         | The overview of the service                                 |
| File                                            | The file as in the [Configs](#configs) view, with its error, source and references. A file under **Uses** or **Used by** opens in that view |
| Log entry                                       | The whole text, the level and the time                      |

**Previous** and **Next**, or the arrow keys up and down, select the neighbor in the list. `Escape`
closes the result. In the input, `Escape` clears the text first.

**Open as tab** opens the full page of the result in a new tab. The Search tab stays as it is. Log
entries and rejected mails have no page and no button. A request in a log inside the right side, for
example the requests of a path, opens its page in the same tab. Back returns to the search with the
same result selected.

Ctrl+click, Cmd+click or middle click on a result in the list opens the search with that result
selected in a new tab, as described in [Tabs](#tabs).

Below 760 px there is room for one side. The list comes first, a click shows the result in the full
width with the button **← Results**.

#### Address and tabs

The address holds the text, the chip, the protocol and the selected result, for example
`/dashboard/search?q=login&group=recorded&selected=...`. A reload, a copied link and Back restore
them. A link with only `?q=<text>` opens the search with that text.

Each Search tab keeps its results, the loaded pages and the scroll position while you look at another
tab. After a reload Mokapi loads the first page again. A new Search tab starts empty, Mokapi doesn't
save the text in the browser.

The list doesn't refresh by itself, so the row you want to read never moves. Click **Search again**
or press `Enter` in the input to see newer events. With [auto refresh](#auto-refresh) on, the search
tells you when there are some, see [New results](#new-results).

#### New results

Open the dashboard with `?refresh=<seconds>` and Mokapi checks the search at every refresh. If
recorded events have arrived that match the text and the protocol, a line appears between the chips
and the list, for example `2 new results` with the button **Show**. The list, the selection and the
scroll position stay as they are. The line doesn't scroll with the list, but the rows move down by
one line when it appears. A screen reader announces the number without moving the focus.

**Show** and **Search again** do the same: they search again with the same text, chip and protocol.
The list is replaced by its first page and scrolls to the top, and pages you loaded with **Load more**
are gone. The selected result stays open on the right. If it isn't in the new list, **Previous** and
**Next** are disabled until you select a result of the list. The line disappears and counting starts
again. After **Show**, the focus moves to the first result, unless you moved it somewhere else
in the meantime. After **Search again** it stays on the button.

Only recorded events are announced, and every event the list would show counts, including log
entries of Mokapi and of your scripts. A request counts once, the terminal lines about it don't
(see [Results](#results)). The number is exact up to 20, above that the line says
`20+ new results`. Results that are older than the shown ones and not loaded yet, for example the
seventh request under **All**, aren't new. Changed services and files aren't announced either, but
**Show** and **Search again** load them. The chips keep the numbers of the last search, so they match the list.

There is no check without auto refresh, with `?refresh=0`, while the chip **Defined** or **Files** is
selected, and in a Search tab that isn't shown. A Search tab that you show again checks once right away.
While the connection is lost nothing is checked, and one check runs after Mokapi is back. Without auto
refresh you still see the results from the last search, so click **Search again** to look for new ones.

#### When there is nothing to show

- Nothing typed, or fewer than 3 characters: what the search finds and three example queries to click.
- No results: `Nothing contains "invoice"`. If it can, the search suggests `invoice*`, which finds
  words that start with it. Only whole words are found, and Mokapi keeps only the latest events.
- A filter without results: which filter has none, and **Clear filter**.
- A text that can't be read, for example an open quote or a field without a value such as `name:`:
  the search says what is wrong and opens the search tips.
- A failed search: `Search failed` with the reason and **Try again**.
- An event that Mokapi doesn't keep any more: `<Request> not found` with a note on the event store,
  and no **Open as tab**.
- A lost connection: the banner, and the list is dimmed, see [Connection lost](#connection-lost). If a
  search didn't reach Mokapi, it runs once more when Mokapi is back. A failure with an HTTP status,
  such as `500`, isn't repeated, click **Try again**.
- New events: with auto refresh on, the line `N new results` with **Show** also appears above
  `Nothing contains "invoice"` and above a filter without results, see [New results](#new-results).
  A failed check shows no message, the next refresh tries again.

Click **Search tips** to show or hide the query syntax. The same search is available from scripts
and tests, see [Search](/docs/configuration/dashboard-api.md#search) in the dashboard API.

### Filter a list

The lists of the [service view](#service-view) (paths, webhooks, topics, channels and mailboxes) have a
text field above them. It matches the name or path and the summary, ignores case and works together
with the tag filter. If no entry matches, the list shows `No match for "<text>"` and a **Clear filter**
button that empties the field, while the right side stays as it is. The text stays while you have the
service open, also if you look at another sub tab of it. Mokapi doesn't save it, so a reload starts
without a filter.

### Group by tag

The lists of HTTP paths, Kafka topics, MQTT topics and WebSocket channels with tags have a switch with
two options:

- **A-Z** shows one list sorted alphabetically. This is the default.
- **By tag** groups the entries under a heading per tag. Hover over a heading to read the tag's
  description from your OpenAPI or AsyncAPI specification. An entry with several tags is listed in
  each of its groups, and marked in each of them while it's selected. Entries without a tag are
  listed last under "Untagged".

If the specification has more than one tag, **Tags** opens a checkbox per tag to show only those. The
chosen tags appear as a chip below the filter. Click the x of the chip to show all tags again. If
the chosen tags leave nothing, the list says `No match for the selected tags` with a **Clear filter**
button. Mokapi remembers the tags and the grouping for each service.

<img src="/docs/get-started/dashboard-http-endpoints-by-tag.png" width="700" alt="The Paths list of an HTTP API grouped by tag, with the overview of the API on the right" />

## Live data

### Auto refresh

By default, the dashboard loads its data when you open a view and doesn't reload it by itself.
Open the dashboard with `?refresh=<seconds>`, for example `/dashboard?refresh=20`, to reload
every 20 seconds. A thin bar at the top of the window shows the time until the next reload. The
parameter stays in the URL when you open other views. A value that isn't a number above 0, such
as `?refresh=0`, leaves auto refresh off.

While auto refresh is on, the logs show a **Pause** button. It stops reloading that log, for
example to read an entry without new ones pushing it down the table. The log shows "Paused"
until you click **Resume**, which reloads it at once. Pause only affects this log, other views
keep updating.

Mokapi doesn't save the pause. A reload of the page or a switch to another tab runs the log
again. If you change a filter or the page while paused, the log loads the new result and runs
again. The demo dashboard has no auto refresh and no **Pause** button.

The [Search](#search) doesn't reload its list, because it would move the result you are reading. It
checks for recorded events that arrived since the last search and shows `N new results` with **Show**,
see [New results](#new-results). It has no **Pause** button. Without auto refresh, the search shows no
such line.

### Connection lost

If Mokapi stops or restarts while the dashboard is open, a banner "Connection lost. Please
restart your Mokapi. Retrying..." appears below the header within about 5 seconds. The data on
screen stays visible but is dimmed, because it may be outdated. Buttons, filters and tabs keep
working, and views you open meanwhile show their loading spinner. Auto refresh pauses.

The dashboard checks `GET /api/info` every 5 seconds. Once Mokapi answers again, the banner
disappears and the views reload their data. HTTP errors such as `404` or `500` don't count as a
lost connection. The demo dashboard doesn't show the banner.

### Service not found or not loaded

If the service of a tab doesn't exist, for example because you removed it from your configuration or
renamed it, the view shows `Service "<name>" not found`. If Mokapi can't load it, the view shows
`Service "<name>" could not be loaded` with the reason and a **Try again** button, which loads the
service again. If a reload fails while the service is already on screen, the message appears above the
data of the last successful load. A [lost connection](#connection-lost) is different: the banner reports it.

## Working with Dashboard

### Jobs

The Jobs page shows your scheduled jobs and their runs. A job is a function you register with
[cron](/docs/javascript-api/mokapi/cron.md) or [every](/docs/javascript-api/mokapi/every.md) in a
script. Open the page with the Jobs icon of the activity bar, which is always shown.

The page has the two sides of a [service view](#service-view). The left side has the tabs **Jobs** (the
default, with the number of jobs) and **Runs**. The right side shows the [overview](#overview-of-the-jobs),
the selected [job](#a-job) or the selected [run](#a-run). A click on a job or a run shows it on the right,
and the list stays beside it with its filter and scroll position.

#### Jobs tab

The Jobs tab has one line per registered job, sorted by name:

| Part     | Description                                                                                       |
|----------|---------------------------------------------------------------------------------------------------|
| Name     | The name of the job. A long name is cut off, its schedule stays visible.                          |
| Schedule | The cron expression or the interval, for example `0 2 * * *` or `1s`                              |
| failed   | Shown in red if the last run failed                                                               |
| Next run | A countdown such as `in 2min 57s`, or `Finished` or `Cancelled` if the job has no further run. `due` means the time has come and no new data has arrived yet. |

**Filter jobs** matches the name and the script file and ignores case. **Only failed** shows the jobs whose last
run failed, and its number counts them. If nothing matches, the list says `Nothing matches the filter` with a
**Clear filter** button. Mokapi doesn't save these two filters.

Click a job to show it on the right. The click replaces the active tab, also if another tab shows the job.
Ctrl+click, Cmd+click or middle click opens a new tab, see [Tabs](#tabs). Up and down move the focus through the
list and Enter opens the job.

The name is the name of the script file, for example `jobs.ts`, unless the job sets the `name` tag.
Jobs of one script therefore share the same name by default. Set the `name` tag in the
[arguments](/docs/javascript-api/mokapi/eventhandler/scheduledeventargs.md) to tell them apart:

```typescript
import { every } from 'mokapi'

export default function() {
    every('1m', () => {
        // sync orders
    }, { tags: { name: 'sync-orders' } })

    every('10m', () => {
        // clean up
    }, { tags: { name: 'cleanup' } })
}
```

Two jobs with the same name are still two entries. Each has its own runs.

#### Overview of the jobs

While no job and no run is selected, the right side shows two lists:

- **Failed last** has the 5 runs that failed last with their reason. A click opens the run. It says `No run failed.`
  if the runs didn't fail, and `No runs yet.` before the first run.
- **Next runs** has the 5 jobs that run next, the soonest first, with the time and the countdown. A click opens the job.
  Without a scheduled job it says `Nothing is scheduled.`

#### A job

<img src="/docs/get-started/dashboard-job-details.png" width="700" alt="The stock sync job with its facts, six bars of its runs with the failed one standing out, and the log of its runs" />

A job shows its name and these facts:

| Fact     | Description                                                                                       |
|----------|---------------------------------------------------------------------------------------------------|
| Schedule | `every 1m` or `cron 0 2 * * *`                                                                    |
| Next run | The date and, while it's in the future, a countdown, for example `2026-11-16 12:00:00 (in 1h 2min 3s)`. `Finished` or `Cancelled` without a further run. |
| Runs     | `3 / 10` if the job has a limit of runs, otherwise only the number of runs                        |
| Script   | The script file of the job. It links to the configuration of the script.                          |
| Tags     | The tags you set on the job, except `name`                                                        |

A job is **Finished** when an `every` or `cron` job has used all its runs. Mokapi keeps it in the list, and a
sentence below the facts explains it, for example `All 6 runs are done (times: 6). It starts again when the script is
reloaded.` If you reload the script, its jobs start again.

Below the facts, **Runs** shows the bars and the log of this job. A job that hasn't run says `Not run yet.` with the
time of its first run, and has neither.

The bars show the last 25 runs, the newest on the right. Their color and height show how a run ended: low for
**Success**, medium for **Warning**, full height for **Error**. A tooltip has the time, the status and the reason, and a
click opens the run. The bars ignore **Only failed** and the page of the log. With fewer than two runs, there are no
bars. For a screen reader they are one image with a name such as `1 of the last 6 runs failed`. The rows of the log lead to the same runs with the keyboard.

The log of the job has one line per run: time, the reason of a failure or a warning (otherwise the last message the
run logged, or `no logs`), the duration and the status. In a narrow right side the duration goes. It works like
the [Runs tab](#runs-tab), with **Only failed**, paging and **Pause**, and shows only the runs of this job, also if
another job has the same name. **Pause** stops the log and the bars together. The countdown goes on.

Mokapi keeps the latest 100 runs of every job by default, see
[`--event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size). If the job ran more
often, the log ends with `Older runs are no longer kept.` The note isn't shown with **Only failed** or while the log
is paused. A frequent job doesn't push out the runs of another job. A reload of the script keeps the runs, but
the number of a run starts at 1 again, so a number can appear twice.

The selected job is part of the address (`?entry=<id>`), so a reload or a shared link opens it again. The id is the one of
`GET /api/jobs`. If Mokapi doesn't know the job any more, the right side says `Job not found`, because its script was
reloaded or removed, and the list stays.

#### Runs tab

The Runs tab lists the runs of all jobs, newest first, also those of jobs that are no longer registered. Until the
first run starts, it shows **No runs yet**. A run opened from a job (or from **Failed last**) belongs here too:
the tab Runs is shown with the run on the right. An address with `#tab-runs` or `?job=<id>` opens this tab.

A row has two lines. The first shows the time, the name of the job with its schedule and the status. The second is
the reason of an error or a warning, otherwise the last message the run logged, otherwise `no logs`. The status is `Success`,
`Warning` or `Error`, the latter in red. While a run is open beside the log, the **Duration** column is hidden.

Mokapi derives the status from the run. The status is **Error** if the run failed or the script
logged a message with level `error`, and **Warning** if the script logged a message with level
`warn`. Otherwise it's **Success**, also if the run has no logs.

The toolbar has these controls:

| Control        | Description                                                                                     |
|----------------|-------------------------------------------------------------------------------------------------|
| Only failed    | Shows just the runs with the status `Error`. The number counts them and respects the other filters. |
| Job chip       | `Job: stock sync` shows only the runs of the job you came from. You can only remove it with its x. The page then shows the runs of all jobs and keeps the open run. |
| Add filter     | The **Name** filter. It's not offered while the job chip is shown.                              |
| Pause          | Shown while [auto refresh](#auto-refresh) is on                                                 |

The **Name** filter matches the name exactly and is case-sensitive, so `Jobs.ts` doesn't find `jobs.ts`. The input
suggests the names of the runs on the current page. A job that only ran on another page isn't suggested, but you can
still type its name. Mokapi saves the filter and **Only failed** in the browser and restores them after a reload. They
are one value for all jobs.

If **Only failed** or a filter leaves no run, the log says `Nothing matches the filter` with a **Clear filter**
button, which removes the filter and **Only failed**.

#### A run

<img src="/docs/get-started/dashboard-jobs-log-panel.png" width="700" alt="The runs of the stock sync job on the left and its third run on the right, with the logged error and the Logs section" />

Click a run, a bar or an entry of **Failed last** to show the run on the right. Above it are `← <job>` (or `← Runs`),
**Newer**, **Older** and **Full details**. Below them the run shows:

| Part      | Description                                                                                      |
|-----------|--------------------------------------------------------------------------------------------------|
| Number    | `Run 3 / 10` with a limit, otherwise `Run 3`, then the name of the job                           |
| Error     | A box with the error of the handler. It's shown once and not repeated in the facts.              |
| Facts     | Status (only if there is no error box), time, duration, schedule and script                      |
| Logs      | The messages the script logged, one line each with its level as text                             |

A run that failed without an exception, because the script only logged with `console.error`, has no error box. Its
status is **Error** and the message is in the logs. **Show in Timeline** below the logs opens the
[Timeline](#timeline) with the run selected, so you can see what it sent or called. It isn't shown in the Timeline itself.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the runs of the
current page of the log. The buttons are disabled at the first and last run of the page. `Escape` closes the run and shows
the job or the overview again. The keys are ignored while you type in an input. **Full details** shows the run in the full
view, `/dashboard/jobs/<id>`, with the same content. A click replaces the active tab, Ctrl+click or Cmd+click opens a new one.
Ctrl+click, Cmd+click or middle click on a row opens the full view in a new tab without selecting the row.

The selected run is part of the address (`?job=<id>`, with `entry=<job id>` if you came from a job). After a reload,
the run opens again, and you can copy the address to share it. If Mokapi doesn't keep the event any more, right
side and the full view show `Run not found` with a note on the event store, and the list stays.

#### States and little room

| State                  | Shown                                                                                 |
|------------------------|---------------------------------------------------------------------------------------|
| No job registered      | `No jobs defined` with a short example and links to the documentation of `every` and `cron`. Runs of removed jobs stay on the Runs tab. |
| Load failed            | `Jobs could not be loaded` with the reason and **Try again**                          |
| Failed reload          | The notice appears above the jobs and runs of the last successful load                |
| Connection lost        | The banner, and the lists are dimmed, see [Connection lost](#connection-lost)         |

A live update with [auto refresh](#auto-refresh) keeps the selected job and run, the filter, the focus and the scroll
position. A new run appears at the top of the log and on the right of the bars.

Where the area right of the sidebar is narrower than 760 px, the page shows one side at a time, like a
[service](#little-room). The list comes first with the link **Overview**. A job or a run takes the full width, with the
button `← Jobs`, `← Runs` or `← <job>` above it.

### Timeline

The Timeline shows what your scripts set in motion. When an event handler or a job produces a Kafka message,
publishes to MQTT, sends a webhook or calls another API with [`mokapi/http`](/docs/javascript-api/mokapi-http/get.md),
Mokapi records that event as an effect of the event that ran the handler. Open the page with the Timeline icon of
the activity bar, which is always shown.

A chain is a root event, for example an HTTP request, with everything that came out of it. An event without effects is
a chain with one event. The list on the left has one entry per chain, newest first. Like the logs of a service, the page has
the list on the left and the selected chain on the right.

<img src="/docs/get-started/dashboard-timeline.png" width="700" alt="The Timeline with the chains on the left and the order request of the Petstore on the right, with its two Kafka messages and the response of the request" />

#### List of chains

An entry shows the time, the badge of the protocol, the title and the status of the root. The line below it shows the first
that applies:

1. The reason of the first failed event of the chain, in the color of the failure. If an effect failed, the protocol of the
   effect comes first, for example `HTTP→: dial tcp ...`.
2. `caused by an event that is no longer kept`
3. The effects by protocol, for example `→ Kafka 2, Mail`.
4. The service of the root. A job without effects has none.

| Control      | Description                                                                                  |
|--------------|----------------------------------------------------------------------------------------------|
| Only failed  | Shows the chains in which any event failed. The number counts chains and respects the other filters. |
| With effects | Hides chains that have a single event.                                                       |
| Protocols    | Shows the chains in which any event belongs to one of the selected protocols. Without a selection, all are shown. |
| Pause        | Shown while [auto refresh](#auto-refresh) is on. Stops reloading the Timeline. It stays on if you change the page or a filter. |

A filter never splits a chain. The list is paged like the logs, and a new chain appears at the top without changing
your page, your selection or the filters.

#### Selected chain

A click on an entry shows its chain on the right: time, service and number of effects, the title of the root and one row
per event. A row shows the offset to the root (`start` for the root, `+4 ms` or `+2.0 s` for an effect), the badge, the title, the
status and the name of the script that caused the event. An arrow marks an effect, indented below the event that caused it, and a failed event has the reason
in its row. An effect that starts later, for example after a `setTimeout` or an `await` of
[delay](/docs/javascript-api/mokapi/delay.md), stays in the chain of its root. The same applies to a `setInterval`
callback, so such a chain keeps growing at its old root.

Below the chain are the details of one event, the same content as the [detail panel](#detail-panel) of its protocol. A click on an entry
selects the first failed event of the chain, or the root if nothing failed. Click another row of the chain to see its details.
**Full details** opens the full view of the event. Ctrl+click, Cmd+click or middle click on a title, in the list or in the chain,
opens the full view in a new tab, see [Tabs](#tabs). A rejected mail has no full view.

| Action                         | Result                                                                                  |
|--------------------------------|-----------------------------------------------------------------------------------------|
| **Newer**, **Older**, Up, Down | Select the chain above or below in the list, also on another page. The buttons are disabled if a filter hides the open chain |
| `Escape`                       | Closes the Protocols menu if it is open, otherwise the chain. The list stays            |
| **Timeline** (button)          | Only with little room: leads back to the list with its scroll position                  |

The keys are ignored while you type in an input or a dialog is open. Below 760 px of room the Timeline shows one side at a
time, like a [service](#little-room): the list first, the chain in the full width after a click. The selected event is part of the
address (`?event=<id>`). It can name a root or an effect and opens its chain, so you can share it. A click replaces the
step in the history.

If you hide the open chain with a filter, it stays on the right and no entry is marked. Without chains the page says
"No events yet". If a filter matches nothing it says "No chain matches the filter" with **Clear filter**, and
"Nothing failed" with **Show all chains** if **Only failed** is the only filter. If Mokapi can't load the events, the page
shows "Timeline could not be loaded" with the reason and **Try again**. A failed reload keeps the chains and shows the notice above them.

Requests that a script sends with `mokapi/http` and webhooks have the badge `HTTP→`. Log lines and the single messages of
an HTTP stream aren't part of the Timeline.

Mokapi links an event to its cause by the id of the cause. If the cause is no longer in the event store, the event
becomes a root and shows "caused by an event that is no longer kept". The Timeline reads at most the latest
1000 events, and each store keeps only as many events as its size allows, 100 per API by default, see
[`--event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size). Older events, and the
chains they belong to, drop out of the view. If the chain you opened has dropped out, the right side says "Event not found".
Increase the store size if chains are incomplete.

Effects of handlers written in Lua don't appear in a chain.

### Configs

The Configs page shows which files Mokapi uses, when each was last updated and why one failed. It lists
specifications, scripts and the files they reference, see
[which files are listed](/docs/configuration/dynamic/overview.md#dashboard).

<img src="/docs/get-started/dashboard-configs.png" width="700" alt="The Configs page with the failed file above the tree on the left and the selected file with its error, the time of the version in use and the marked line of its source on the right" />

The files are on the left, in their folders, with one root per source: a local folder, a Git repository with its
branch, an HTTP host, an NPM package, the playground or the CLI. The root of local files is the longest folder
that all of them share. A folder with 12 files or more is closed at first. The right side shows the five files
**Changed last** and the **Sources** until you select a file.

A selected file has its name, its URL with a copy button, the provider, the branch of a Git file and the last
update. Below them are three tabs. **Source** shows the content that Mokapi read last, also if it wasn't applied.
**Uses** lists the files that it references, imports or opens, and **Used by** the files that do this with it.
Click a file in one of them to show it and open its folders in the list.

#### Files with errors

A file has an error if Mokapi can't parse or validate it, or if a script fails while it's loaded. Errors of event
handlers and jobs aren't errors of the file. Failed files are at the top of the list with their reason, and the
header counts them. The right side says what Mokapi does now:

| Title                   | When                                               | What Mokapi does |
|-------------------------|----------------------------------------------------|------------------|
| Not loaded              | A specification or data file without a version in use | Nothing in this file is active. |
| Last change not applied | A specification or data file that was loaded before | It still uses the old version, and the page shows its time. |
| Script failed           | A script                                           | Only what the script registered before the error is active. |

Fix the file and save it. Mokapi reloads it (and runs a script again), and the error disappears.

If Mokapi knows the line of the error, the reason starts with it, for example `Line 17: `, and the source marks
that line. **Go to line 17** scrolls to it. If a file fails because of a file it references, the reason names that
file.

#### Find a file

The filter above the list matches parts of the URL or of the source and file path, and ignores case. While it has
text, all folders with a match are open and the failed files at the top are hidden.

In the list, the arrow keys up and down move the focus, right and left open and close a folder, left on a file
goes to its folder and `Enter` opens the file. `Escape` closes the selected file. A click stays in the current tab,
Ctrl+click, Cmd+click or middle click opens a new one, see [Tabs](#tabs). Each file you select is a step in the
browser history, and its address, `/dashboard/config/<id>`, can be shared. Below 760 px of room the page shows one
side at a time, like a [service](#little-room), with the button **← Configs** above a file.

### Faker

The Faker page shows the tree of nodes that Mokapi uses to generate data, and lets you try the
generator. See [Validate in the Dashboard](/docs/get-started/test-data.md#validate-in-the-dashboard)
for a walkthrough.

<img src="/docs/get-started/dashboard-faker-explorer.png" width="700" alt="The Faker page with the tree, the Try it card and the details of a node" />

The page has three cards:

| Card         | Description                                                                                  |
|--------------|----------------------------------------------------------------------------------------------|
| Faker tree   | The nodes with their attributes. Filter by name or attribute, switch on **Custom only** to show only nodes changed by a script, or click **Reload** to fetch the tree again. |
| Try it       | Enter a property path and a schema, click **Generate** and see the value and which node produced each part of it. |
| Node details | Name, path, attributes, weight, dependencies and whether the node is custom. **Generate** creates a value from this node. |

Scripts can add and change nodes while Mokapi runs, so the page doesn't refresh by itself. Click
**Reload** to see the current tree. The selected node is part of the address, so you can share it.

### Playground

The Playground lets you write and run Mokapi scripts in the dashboard, without a script file on disk. A
script changes your mocks like any other script, for example with an event handler or a job. Open the page with
the Playground icon of the activity bar.

Running scripts is off by default. Start Mokapi with
[`--api-playground`](/docs/configuration/static/cli-flags#api-playground) to turn it on:

```bash
mokapi --api-playground
```

Without the flag you can still open the page and edit scripts, but **Run** and **Stop** are disabled and a notice
shows the command. A script runs with the rights of the Mokapi process, so read the
[security note](/docs/configuration/local-setup.md#script-playground) before you enable it.

<img src="/docs/get-started/dashboard-playground.png" width="700" alt="The Playground with a script, its status, the Run button and the output with one entry per request" />

#### Start page

`/dashboard/playground` lists your scripts with their status and, below them, the templates. A script is
`/dashboard/playground/<name>`, so you can bookmark or pin it. The address only works in the browser that
holds the script, see [Saved scripts](#saved-scripts).

**Empty script** asks for a name and creates a script without content. A name ends with `.js` or `.ts`. A template
creates a script that runs without changes, see [Templates](#templates).

#### Scripts

A script page has the editor on the left, the output on the right and a bar above them with the name of the script,
its status and the actions. The name opens a menu to switch to another script.

| Status  | Description                                                              |
|---------|--------------------------------------------------------------------------|
| running | Mokapi runs the script. Its handlers and jobs are active.                |
| stopped | The script isn't running. This is the status of a new script.            |
| failed  | The script failed while Mokapi loaded it. The editor marks the line of the error, if Mokapi knows it. |

**Run** (`Ctrl+Enter`, `Cmd+Enter` on a Mac) runs the script. It works in the editor and on the rest of the page. A running
script shows **Run again**, which replaces the running version, and **Stop**, which removes its handlers and jobs.
**Download** saves the script as a file. **Rename** and **Delete** are in the menu **More actions**. Renaming or
deleting a running script stops it first.

**Delete** removes the script at once. For 8 seconds a message offers **Undo**, which brings it back at its place, stopped.

Above the editor, notices tell you what you need to know about the script:

| Notice        | When                                                                                          |
|---------------|-----------------------------------------------------------------------------------------------|
| Script failed | The load failed. It shows the reason and **Go to line** if Mokapi knows the line.            |
| Changed       | You edited the script after you ran it. Mokapi still runs the old version. **Run again** applies your changes, **Discard changes** brings back the running version. The script is marked `changed` in the lists. |
| Rejected      | Mokapi refused to run, stop or delete the script. It shows the reason and **Dismiss**.        |
| Turned off    | Running scripts is off. It shows the command with **Copy**, and the link to the security note. |
| Demo          | In the [demo dashboard](/dashboard-demo) scripts can't run. You can edit and download them.    |

A script can import only Mokapi modules, for example `mokapi`, `mokapi/http` or `mokapi/faker`. A relative import
such as `./helper` fails.

#### Saved scripts

Mokapi doesn't write your scripts to the project. The dashboard saves them in the localStorage of your browser, so
another browser or a cleared site doesn't have them. Use **Download** to keep a copy. A script that runs lives in the
memory of Mokapi. If Mokapi restarts, the running scripts are gone, but your saved scripts stay in the browser and you
can run them again.

#### Templates

Pick a template on the start page, choose the API, topic or operation it uses, edit the name and click **Create**.
Mokapi fills the choices from the APIs it has loaded.

| Group           | Templates                                                                                     |
|-----------------|-----------------------------------------------------------------------------------------------|
| HTTP            | Change the response (status, data), Simulate an error with a delay, Middleware with use()     |
| Async protocols | Kafka message on an HTTP request, MQTT message every 10 s with every, WebSocket answer        |
| Data            | fake() with a schema, Shared state between handlers                                           |

A template is disabled if no API it needs is loaded, for example the Kafka template without a Kafka API. Two
templates need a bit more: "fake() with a schema" needs an HTTP operation with a response schema, and "Shared state
between handlers" needs a path with both a POST and a GET operation. The reason is shown in the template.

#### Output

The output shows what your script did, one entry for each of these, the newest first:

- the load of the script, `Script loaded` or `Script failed`
- a request, message or mail that one of your handlers was called for
- a run of a job

An entry shows the time and what the script logged for it, with the level `warn` or `error` marked. Every handler call
has an entry, also if the script logged nothing. It then says `No output`. The header counts the errors, and **Clear**
empties the output.

An entry for an event has the title of the event, for example the method and the path of a request, and its status.
Click the title to open the event in a new dashboard tab, so the script and its output stay as they are. A rejected
mail has no page and no link. The title appears once Mokapi has the event, which for a request is after your handler
has answered. If Mokapi no longer keeps the event, the entry says `Event no longer available` and keeps its lines.

An entry with more than 6 lines shows the first 5 and every error. A line such as `14 lines hidden` marks what is
left out before an error, and **Show 22 more** opens the whole entry.

After the load the output asks you to send a request to one of your mocks. It stays at `Script loaded` until one of
your handlers or jobs is called.

Mokapi drops the output of a script when you stop it. The dashboard shows the output of a stopped script until you
reload the page, then it's gone. The dashboard keeps at most 500 entries per script.

#### Playground scripts in other views

A script from the playground has the name `playground:/<name>`, for example `playground:/orders.ts`. Wherever the
dashboard shows the script, for example as the file of a job or a handler, it adds a **playground** badge to the name.

In the [demo dashboard](/dashboard-demo) the page opens, but **Run** and **Stop** are disabled with the hint
"Running scripts is not available in the demo".

### System

The System view answers two questions: what uses Mokapi's memory, and how was Mokapi started. It is read-only. Open it
with the icon at the bottom of the activity bar, or with **Uptime** and **Memory** in the heading of the
[Overview](#overview). The tab **Memory** is at `/dashboard/system`, the tab **Startup** at `/dashboard/system/startup`, and
every API has an address of its own, so you can pin or share each of them.

<img src="/docs/get-started/dashboard-system.png" width="700" alt="The System view with the event stores on the left and the selected Swagger Petstore on the right, with its size, the New size field and the config file snippet" />

Like [Jobs](#jobs), the view loads its data when you open it and with **Refresh**. It reloads by itself only with
[`?refresh=<seconds>`](#auto-refresh). The same data is available as [`GET /api/system/memory`](/docs/configuration/dashboard-api.md#system-memory)
and [`GET /api/system/config`](/docs/configuration/dashboard-api.md#startup-configuration), which you can call with
`curl` from inside a pod.

#### Memory

The list on the left has one entry per API, largest first, with the estimated size of its events and a bar relative to the largest.
Below the APIs are the stores that belong to none: **Logs**, **Jobs**, **Outgoing HTTP requests** and **Events without an API**.
**Default size** is the last entry. **Overview** is the first one and the way back from an API. Below 760 px of room the view shows
one side at a time, like a [service](#little-room), with the button **← Event stores**.

The overview shows, from top to bottom:

- **What uses the memory:** the Go heap, the memory Mokapi took from the operating system and `GOMEMLIMIT` if it is set. In a Linux
  container it also shows the usage and the limit of the container. A value that isn't available, for example the container on macOS
  or Windows, is left out. The bar splits the memory into the event stores, the rest of the Go heap, what lies outside of it and,
  with a limit, what is free.
- **Event stores:** what they use now and at least what they use when full, and how many stores without events aren't counted.
- **Search index:** its state, where it is, the number of documents and its size on disk. An index in memory is part of the Go heap.
  **Move or turn off** shows the flags.

The sizes are estimates. Mokapi adds up the data an event keeps, such as bodies, headers, keys, values and mails. The sum is a little
below the real usage. **When full** is the average size of an event times the maximum of the store. It only counts stores that
already have events, so it is a minimum.

If the container has a limit and its usage plus what the event stores can still grow by is above it, the overview starts with
a warning, for example `With full event stores Mokapi needs at least ≈ 1.5 GB, the container limit is 512 MB.` It names the API that grows the
most. Its button opens that API and puts the focus into **New size**. Without a limit there is no warning.

#### Choose the event store size

Select an API to see its size, when it's full, its events and its maximum, then **Change size** and a table of its paths, webhooks or topics.
The table lists the largest first. Entries without events are one line that opens (`6 paths without events`), and with more than 20 entries with events, **Show all** lists the rest.

The size is the number of events that Mokapi keeps per path, webhook or topic, not per API. An HTTP API with 13 paths and webhooks and a size
of 500 keeps up to 6,500 events. Stream messages of an HTTP path have their own maximum, `streamSize`. The text above the
field names where the current size comes from: the entry of the API, the default entry or the built-in value, and the flag,
variable or config file that set it. The size of a mail API only applies to its log. The stored mails are limited by `maxInboxMails`.

Type a number into **New size** and the view shows the estimate before and after, for example `500 → 50: at least ≈ 1.2 GB → ≈ 123 MB when full`.
The estimate applies the new size to every store with events and leaves the stream messages as they are. Below the field are the
lines to copy, as **Config file**, **CLI** or **Environment**, with the name of your API and the size you entered:

```yaml
event:
  store:
    Swagger Petstore:
      size: 50
```

The config file works for every name. The CLI flag and the variable only exist for names of the letters a to z in lowercase, so
the view offers them only then, and says why a form is left out. `--event-store` and `MOKAPI_EVENT_STORE` take one entry, a second
one replaces the first. Restart Mokapi to apply a size, the view doesn't change it. See
[`event-store-default-size`](/docs/configuration/static/cli-flags#event-store-default-size) and
[`event-store-<name>-size`](/docs/configuration/static/cli-flags#event-store-name-size).

**Default size** has the same help for every store without an entry of its own. Logs, jobs and outgoing HTTP requests have
no entry of their own, so they use it and link to it.

#### Startup

The tab **Startup** shows how Mokapi was started. It uses the full width. At the top is the path of the config file with a button to
copy it. If Mokapi found none, the tab says so and lists where it looked. Next to the number of values set is the switch **Show defaults**.

Below are the values that were set, in one group per source: **CLI flags**, **Arguments**, **Environment variables** and
**Config file**. Each has the key, the value, and for flags and variables the name of the flag or the variable. A value that
several sources set is listed once, under the source that won. The values it replaced stand below it, for example
`replaces 100 from the config file`. See [Precedence](/docs/configuration/overview.md#precedence).

A group without a value stays and says so, for example `No variable starting with MOKAPI_ was used.` That is the answer to "did my
variable arrive?". If a variable is missing from its group, Mokapi didn't use it: check that it reaches the process and
that its name matches an option in the [flag reference](/docs/configuration/static/cli-flags).

Mokapi masks secrets before the dashboard gets them, also in replaced values. Keys show as `••••••`, unless the value is the path of
a file. URLs lose user, password and the values of the query, so `https://host/spec.yaml?token=••••••` still shows which spec Mokapi
loads. An inline config only shows its number and size. A screen reader hears `hidden by Mokapi` for a masked value.

### Generate sample data from the specification

HTTP request and response bodies, Kafka and MQTT topics and WebSocket channels have an
**Example & Validate** button next to their schema. It opens a dialog with an editor. Click
**Example** to generate data from the schema, then edit it, copy it to the clipboard or download
it.

<img src="/docs/get-started/dashboard-endpoint-example-validate.png" width="700" alt="The request body of an HTTP endpoint with the Example & Validate button" />

### Validate data

Paste or edit data in the same dialog and click **Validate** to check it against the schema. The
footer shows **Valid** or **Failed**. The number of violations and their
[table](#validation-errors) appear above the editor, for example for a missing required property in a request
body. A long list scrolls by itself, so the editor stays visible. The validator shows all violations.

<img src="/docs/get-started/dashboard-validate-error.png" width="700" alt="The Data Validator dialog showing a validation error for a request body" />

## Next steps

- [Dashboard API](/docs/configuration/dashboard-api.md): the REST API behind the dashboard, including the endpoint that validates an HTTP request and response
- [Dashboard Configuration](/docs/configuration/dashboard.md): change the port, the path prefix or run the dashboard behind a reverse proxy
