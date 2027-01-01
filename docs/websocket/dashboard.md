---
title: Analyze your mocked WebSocket API in Dashboard
description: See the channels of your mocked WebSocket APIs in the dashboard, inspect the messages and connections Mokapi handled and filter them by path or client.
---
# Analyze your mocked WebSocket API in Dashboard

Every WebSocket API that Mokapi mocks gets its own view in the dashboard: its channels, the
messages that clients and Mokapi exchanged, the connected clients and the files it was loaded
from. Use it to check that a message arrived, to read its value, to see why a message was rejected
and to find the messages of one path or client.

## Overview of your mocked WebSocket API

Mocked WebSocket APIs are listed in the WebSocket group of the sidebar. Click the entry to open
the view of the API in a tab.

The view has two sides. On the left are the header with the type and the name of the API, with
**Export** at the end, the sub tabs and the list of channels. On the right is the selected channel, or
the overview of the API while no channel is selected. The overview shows the description, the version
and the contact, and **Failed last**, the last 5 failed messages with
their reason. A click on one opens it in the **Messages** sub tab. See
[Service view](/docs/get-started/dashboard.md#service-view) for how the two sides, the keyboard and
narrow windows work.

**Export** downloads the API as an
[AsyncAPI specification](/docs/kafka/export-asyncapi.md) (JSON or YAML) or as a [Bruno collection](/docs/websocket/export-bruno.md).
The view has five sub tabs. Switch between them with a click or with the arrow keys left and
right, **Home** and **End**. The first sub tab shows the number of its entries. If the left side is
too narrow for all of them, the row scrolls sideways.

| Sub tab  | Content                                                                              |
|----------|--------------------------------------------------------------------------------------|
| Channels | The list of all channels with their number of messages and failed messages. A click shows the channel on the right. |
| Messages | The message log for this API on the left and the selected message on the right, see [Message log](#message-log) |
| Servers  | The servers from the specification, with host, description and tags                  |
| Clients  | The clients connected to this API, see [Connection events](#connection-events) |
| Configs  | The files Mokapi loaded for this API, for example the specification and patches      |

Click the **WebSocket** heading in the sidebar to open the WebSocket page. It shows the
[metrics](#metrics), the list of all WebSocket services and the log of all their messages.

The service list has the columns Name, Description, **Messages**, **Failed** and **Last**. **Last**
shows only the time for a message from today, month, day and time for an earlier day this year, and
only the date for an earlier year. Hover over the value to see the full timestamp. `never` means there
was no message yet.

If Mokapi can't load the service, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Channels list

Each channel is one line with its path, `2 failed` in red if messages don't match the specification
(the same as the **Errors** [metric](#metrics); the sidebar shows the number too) and its number of
messages. A path with a template such as `/chats/{roomId}` is one channel. A long path breaks after a
`/` and isn't cut off. Hover over a channel to see its summary.

Type in the field above the list to filter the channels by path or summary. The filter ignores case. If no
channel matches, the list shows `No match for "<text>"` and a **Clear filter** button, and the channel on
the right stays. If your channels have tags, **Tags** and the switch **A-Z** / **By tag** are next to
the field, see [Group by tag](/docs/get-started/dashboard.md#group-by-tag).

Click a channel to show it on the right. The list keeps its filter, its scroll position and its focus.
If the open channel shows the **Config** sub tab, the next channel shows it too, otherwise the first sub tab. With the
focus in the list, the arrow keys up and down move to the next channel and `Enter` opens it. If the
open path is an instance of a template such as `/chats/{roomId}`, for example `/chats/general`, the
list marks the template.

## Metrics

The WebSocket page starts with three tiles: **Messages**, **Errors** and **Last Message**.
**Errors** counts the messages that don't match the specification, in both directions. An error
thrown by an event handler isn't counted. **Last Message** shows the time of the latest message as
relative time (for example "2 minutes ago") with the absolute time below it, or `-` if there was no
activity yet.

The values cover all WebSocket services, and a value that doesn't exist yet shows `0`. They update
with [auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Channel view

Click a channel in the **Channels** list to open it. The header of the view shows the path with a star beside it
that pins the channel and, from the specification, the title, summary and description of the channel. Below it are two sub tabs: **Messages** with the log of this channel and
**Config** with the message definition and its schema. For a channel with a template path such as
`/chats/{roomId}`, the view of the template also lists the paths Mokapi has seen. Click a path to
open it.

## Message log

The message log lists the messages of your channels, newest first. It shows the messages that Mokapi
still keeps in memory.

| Column  | Content                                                                              |
|---------|--------------------------------------------------------------------------------------|
| Time    | Time of day, with month and day if it wasn't today. Hover over it to see the full date. |
| Message | Direction, path and client address on the first line, the value below                |
| Service | The name of the service, only in the log of all services                             |

The direction is a label. `send` is a message that the client sent to Mokapi, `receive` a message
that Mokapi sent to the client. Hover over the label to see this as text. The server address is in
the [message details](#message-details).

A failed message shows why in place of its value, in red. The line starts with `Invalid message:` if
the message doesn't match the specification and with `Script error:` if an event handler threw an
error. For a validation error, the line shows the message id and its
[first violation](/docs/get-started/dashboard.md#validation-errors), for example
`Invalid message: ChatMessage: required properties are missing: text`. Hover over the line to read a reason
that is cut off. The [overview](/docs/get-started/dashboard.md#what-counts-as-a-problem) counts problems the same way.

Until the first message arrives, the log shows **No messages yet**. If the log can't be loaded, it
shows the reason and a **Try again** button.

You find the log in these places:

- the **Messages** sub tab of a WebSocket service
- the view of a channel, which shows only the messages of this channel. For a channel with a
  template path such as `/chats/{roomId}`, the view of the template shows the messages of all its
  instances and the view of an instance shows only its own. A click on a row opens the **Messages** sub tab of the
  service, filtered by the channel (chip `Path: /chats/general`), with the message on the right. See
  [Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service) for the way back, the chip and narrow windows.
- the view of a client, which shows only the messages of this client. The log is hidden if the
  client has no messages, no filter is active and **Only failed** is off.
- the WebSocket page, which you open with the **WebSocket** heading of the sidebar. It shows the
  log of all services.
- `/dashboard/websocket/log/<service>`, the log of one service, for example
  `/dashboard/websocket/log/WebSocket Chat API`
- `/dashboard/websocket/log`, the log of all WebSocket services

In the Messages sub tab, click the icon **Open as tab** beside **Pause** to open the log of this service in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Messages" for the log of all
services and "`<service>` messages" for one service.

<img src="/docs/websocket/dashboard-message-log.png" width="700" alt="The Messages sub tab of a WebSocket service with the message log on the left and the selected message with its value on the right" />

### Message details

Click a row to show the message on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is
highlighted. A failed
message has a box with status and full reason at the top. For a validation error, the box says that the
message matches none of the messages of the channel, for example
`Matches none of the 2 messages of /chats/{roomId}`, or for a channel with one message
`Does not match the message of /chat`. Below it, the details show:

- the path (a link to the channel)
- the time
- the direction (`send` or `receive`), as a badge

Below the head, the message has these sub tabs:

| Sub tab    | Content                                                                                      |
|------------|----------------------------------------------------------------------------------------------|
| Value      | The value of the message. This is the default.                                               |
| Details    | Client, source, destination and content type, plus the event handlers that ran for the message. |
| Errors     | The [validation errors](/docs/get-started/dashboard.md#validation-errors), one table per message id. Only shown for invalid messages, which open on this sub tab until you pick another one. |

The Details sub tab also shows a **Script** field for messages that a script sent with
`mokapi.websocket(...).send()`. It links to the script. Messages that an event handler sent with
`client.send`, `reply` or `broadcast` have no Script field. The Event Handlers section only appears
if a handler ran for the message.

Mokapi checks a message against every message of its channel, so the **Errors** sub tab has a table for each
message id. Each one has the buttons **Schema**, which opens the expected schema, and **Validate**, which
opens the validator with the received value.

Click **Full details** to show the message in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the path, the time,
the client, the content type and the **Script** of a message that a script sent. Below it are the section
**Validation errors** of an invalid message, with the same tables, and the sections **Event Handlers** (if a handler ran) and **Value**.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the messages of
the current page. The buttons are disabled at the first and last message of the page. Press
`Escape` to close the message and show the overview again. The keys are ignored while you type in an input or
a dialog is open.

The selected message is part of the address (`?message=<id>`). After a reload, the message opens
again, and you can copy the address to share the message with a colleague. Mokapi only keeps
a limited number of messages in memory. If Mokapi has dropped the message, the panel shows
"WebSocket message not found".

In a window with little room (less than 760 px right of the sidebar), the message is shown in the full width and the button
back above it is called **Messages**, or `← /chats/general` while the log is filtered by a channel. On a phone the log hides the client address
and moves the time below the message. The log of all services, the log of a client and the page that **Open as tab** leads to show
the message in the [detail panel](/docs/get-started/dashboard.md#detail-panel) beside the log.

<img src="/docs/websocket/dashboard-message-log-panel.png" width="700" alt="The WebSocket message log with the detail panel open on the Value sub tab" />
<img src="/docs/websocket/dashboard-message-validation.png" width="700" alt="The detail panel of an invalid WebSocket message on the Errors sub tab" />

### Filter messages

Click **Only failed** above the table to see just the failed messages. The number on the button
counts them and respects your other filters. If there are none, the log shows **Nothing failed** and
a **Show all messages** button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters that aren't active
yet:

| Field   | Description                                                      |
|---------|------------------------------------------------------------------|
| Service | Only in the log of all services. Select one service.             |
| Path    | The path of a channel. The input suggests the known template paths. |
| Client  | The client id                                                    |

Each filter takes a single value. A view doesn't offer the fields it already fixes: the log of a
service has no Service filter, the view of a channel has no Path filter and the client view has no
Client filter.

For a channel with a template path such as `/chats/{roomId}`, the Path filter takes the template
path and matches the messages of all its instances. A concrete path like `/chats/general` matches
nothing.

If no message matches, click **Clear filter** to remove all filters, including **Only failed**.
Mokapi saves the filters and **Only failed** in the browser, separately for the log of all services, for each
service, for each channel (and instance of a template channel) and for each client. It restores
them after a reload.

<img src="/docs/websocket/dashboard-message-log-filter.png" width="700" alt="The WebSocket message log with a Service filter chip and the open Path popover" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a message without new ones pushing it down the table.
Click **Resume** to reload it at once. New messages appear on top while the log runs,
and the selected message stays selected.

## Connection events

Click a client in the **Clients** sub tab to open its view. Its header shows the client address and
the facts Service and Server (the server address). Below, the view has two logs, **Messages** and
**Connection events**. The view exists while the client is connected. After that it shows
"Websocket client `<id>` not found".

A row of **Connection events** shows the time, the type (`Connect` or `Close`) and the channel. A
`Close` event has a second line with the reason and who closed the connection, for example
`connection closed, closed by client`. A connection that Mokapi closed because of an invalid message
isn't marked as failed here, the message is. If a `connect` or `close` handler threw an error, the
second line shows `Script error:` and the message. This log has no **Only failed** button. Each row
opens in a detail panel, in the same way as a message.

### Request details

Click a row to open the details of the event in the
[detail panel](/docs/get-started/dashboard.md#detail-panel). A failed event has a box with status
and reason at the top of the panel. Below it, the panel shows the type as a badge, for example
`Connect`, and the time, followed by:

- the channel (a link to the channel)
- the client
- for a `Close` event, the reason and who closed the connection (**Closed By**)
- the event handlers that ran, if there are any

Click **Full details** to show the request in the full view. A click replaces the active tab,
Ctrl+click, Cmd+click or middle click on **Full details** opens a new one. Ctrl+click, Cmd+click or
middle click on a row does the same without selecting the row. The full view has a header with the type, the time, the
channel, the client and, for a `Close` event, the reason and who closed the connection, followed by the section
**Event Handlers** if a handler ran. **Newer**, **Older**, the arrow keys
and `Escape` work as in the [message details](#message-details). If the panel covers the view, the
button back to it is called **Events**.

The selected request is part of the address (`?request=<id>`). After a reload, the panel opens
again, and you can copy the address to share the request. If Mokapi has dropped the request, the
panel shows "WebSocket event not found".

A client view has two logs but only one panel: selecting a request closes the message panel and selecting a
message closes the request panel. **Pause** and **Resume** work as described in
[Pause the log](#pause-the-log) and also apply to the request log.

<img src="/docs/websocket/dashboard-client-requests.png" width="700" alt="The view of a WebSocket client with the Connection events table and the detail panel of a Connect event" />

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
