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

The header shows the type, name, version and contact of the API in one row, with **Export** at the
end, and the description below. **Export** downloads the API as an
[AsyncAPI specification](/docs/kafka/export-asyncapi.md) (JSON or YAML) or as a [Bruno collection](/docs/websocket/export-bruno.md).
Below, the view has five sub tabs. Switch between them with a click or with the arrow keys left and
right, **Home** and **End**. The first sub tab shows the number of its entries.

| Sub tab  | Content                                                                              |
|----------|--------------------------------------------------------------------------------------|
| Channels | All channels with summary, number of messages, failed messages and the time of the last message. A template path such as `/chats/{roomId}` shows how many paths it has seen. |
| Messages | The message log for this API, see [Message log](#message-log)                        |
| Servers  | The servers from the specification, with host, description and tags                  |
| Clients  | The clients connected to this API, see [Connection events](#connection-events) |
| Configs  | The files Mokapi loaded for this API, for example the specification and patches      |

Click the **WebSocket** heading in the sidebar to open the WebSocket page. It shows the
[metrics](#metrics), the list of all WebSocket services and the log of all their messages.

The service list has the columns Name, Description, **Messages**, **Failed** and **Last**. **Last**
shows only the time for a message from today, month, day and time for an earlier day this year, and
only the date for an earlier year. Hover over the value to see the full timestamp. `never` means there
was no message yet.

The Channels table has the columns **Path**, **Summary**, **Messages**, **Failed** and **Last**.
**Failed** counts the messages that don't match the specification, the same as the **Errors**
[metric](#metrics). A number above zero is red, a zero is muted. The sidebar shows the number of
failed messages of a service too, for example `2 failed`. Type in the field above the table to filter
the channels by path or summary. If no channel matches, the table shows **No match** and a
**Clear filter** button. In a narrow view, the Summary column goes first, and below 480 px the Last
column goes too.

If Mokapi can't load the service, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Metrics

The WebSocket page starts with three tiles: **Messages**, **Errors** and **Last Message**.
**Errors** counts the messages that don't match the specification, in both directions. An error
thrown by an event handler isn't counted. **Last Message** shows the time of the latest message as
relative time (for example "2 minutes ago") with the absolute time below it, or `-` if there was no
activity yet.

The values cover all WebSocket services, and a value that doesn't exist yet shows `0`. They update
with [auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Channel view

Click a channel in the **Channels** sub tab to open it. The header of the view shows the path and, from the
specification, the title, summary and description of the channel. Below it are two sub tabs: **Messages** with the log of this channel and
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
error. Hover over the line to read a reason that is cut off. The
[overview](/docs/get-started/dashboard.md#what-counts-as-a-problem) counts problems the same way.

Until the first message arrives, the log shows **No messages yet**. If the log can't be loaded, it
shows the reason and a **Try again** button.

You find the log in these places:

- the **Messages** sub tab of a WebSocket service
- the view of a channel, which shows only the messages of this channel. For a channel with a
  template path such as `/chats/{roomId}`, the view of the template shows the messages of all its
  instances and the view of an instance shows only its own.
- the view of a client, which shows only the messages of this client. The log is hidden if the
  client has no messages, no filter is active and **Only failed** is off.
- the WebSocket page, which you open with the **WebSocket** heading of the sidebar. It shows the
  log of all services.
- `/dashboard/websocket/log/<service>`, the log of one service, for example
  `/dashboard/websocket/log/WebSocket Chat API`
- `/dashboard/websocket/log`, the log of all WebSocket services

In the Messages sub tab, click **Open as tab** to open the log of this service in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Messages" for the log of all
services and "`<service>` messages" for one service.

<img src="/docs/websocket/dashboard-message-log.png" width="700" alt="The Messages sub tab of a WebSocket service with the message log, the chips and the Open as tab link" />

### Message details

Click a row to open the details of the message in the
[detail panel](/docs/get-started/dashboard.md#detail-panel). The selected row is
highlighted. While the panel is open beside the log, the **Service** column is hidden. A failed
message has a box with status and full reason at the top of the panel. Below it, the panel shows:

- the path (a link to the channel)
- the time
- the direction (`send` or `receive`), as a badge

Below the head, the panel has these sub tabs:

| Sub tab    | Content                                                                                      |
|------------|----------------------------------------------------------------------------------------------|
| Value      | The value of the message. This is the default.                                               |
| Details    | Client, source, destination and content type, plus the event handlers that ran for the message. |
| Validation | The validation errors of the message. Only shown for invalid messages.                       |

The Details sub tab also shows a **Script** field for messages that a script sent with
`mokapi.websocket(...).send()`. It links to the script. Messages that an event handler sent with
`client.send`, `reply` or `broadcast` have no Script field. The Event Handlers section only appears
if a handler ran for the message.

Click **Full details** to show the message in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the path, the time,
the client, the content type and the **Script** of a message that a script sent. Below it are the validation
errors of an invalid message and the sections **Event Handlers** (if a handler ran) and **Value**.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the messages of
the current page. The buttons are disabled at the first and last message of the page. Press
`Escape` or click **Close** to close the panel. The keys are ignored while you type in an input or
a dialog is open.

The selected message is part of the address (`?message=<id>`). After a reload, the panel opens
again, and you can copy the address to share the message with a colleague. Mokapi only keeps
a limited number of messages in memory. If Mokapi has dropped the message, the panel shows
"WebSocket Message not found".

If the panel covers the view, the button back is called **Messages**, see
[Detail panel](/docs/get-started/dashboard.md#detail-panel). In a
narrow window, the log also hides the **Service** column, and on a phone it hides the client address
and moves the time below the message.

<img src="/docs/websocket/dashboard-message-log-panel.png" width="700" alt="The WebSocket message log with the detail panel open on the Value sub tab" />
<img src="/docs/websocket/dashboard-message-validation.png" width="700" alt="The detail panel of an invalid WebSocket message on the Validation sub tab" />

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
panel shows "WebSocket Event not found".

A client view has two logs but only one panel: selecting a request closes the message panel and selecting a
message closes the request panel. **Pause** and **Resume** work as described in
[Pause the log](#pause-the-log) and also apply to the request log.

<img src="/docs/websocket/dashboard-client-requests.png" width="700" alt="The view of a WebSocket client with the Connection events table and the detail panel of a Connect event" />

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
