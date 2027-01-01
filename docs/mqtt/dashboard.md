---
title: Analyze your mocked MQTT API in Dashboard
description: See the topics, clients and messages of your mocked MQTT clusters in the dashboard, inspect each message and request and filter the log by topic or client.
---
# Analyze your mocked MQTT API in Dashboard

Every MQTT cluster that Mokapi mocks gets its own view in the dashboard: its topics, the messages
published to them, the connected clients and the files it was loaded from.

## Overview of your mocked MQTT cluster

Mocked MQTT clusters are listed in the MQTT group of the sidebar. Click the entry to open the view
of the cluster in a tab.

The view has two sides. On the left are the header with the type and the name of the cluster, with
**Export** at the end, the sub tabs and the list of topics. On the right is the selected topic, or the
overview of the cluster while no topic is selected. The overview shows the description, the version and
the contact, and **Failed last**, the last 5 failed messages with their reason. A click on one opens it
in the **Messages** sub tab. See
[Service view](/docs/get-started/dashboard.md#service-view) for how the two sides, the keyboard and
narrow windows work.

**Export** opens a dialog to download the cluster as an
[AsyncAPI specification](/docs/kafka/export-asyncapi.md) in JSON or YAML, or to copy its URL.
The view has five sub tabs. Switch between them with a click or with the arrow keys left and
right, **Home** and **End**. The first sub tab shows the number of its entries. If the left side is
too narrow for all of them, the row scrolls sideways.

| Sub tab  | Content                                                                              |
|----------|--------------------------------------------------------------------------------------|
| Topics   | The list of all topics with their number of messages. A click shows the topic on the right. This is the default. |
| Messages | The log of the messages for this cluster on the left and the selected message on the right, see [Message log](#message-log) |
| Servers  | The servers from the specification, with host, description, tags and `mqtt` bindings |
| Clients  | The connected clients and kept sessions, with client id, address and protocol version |
| Configs  | The files Mokapi loaded for this cluster, for example the specification and patches  |

Click the **MQTT** heading in the sidebar to open the MQTT page. It shows the [metrics](#metrics),
the list of all MQTT clusters and the message log of all of them.

The cluster list has the columns Name, Description, **Messages** and **Last**. **Last** shows only
the time for a message from today, month, day and time for an earlier day this year, and only the date
for an earlier year. Hover over the value to see the full timestamp. `never` means there was no
message yet.

If Mokapi can't load the cluster, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Topics list

Each topic is one line with its name and its number of messages. Unlike HTTP, the list shows no
failed count. A long name breaks after a `/` or `.` and isn't cut off. Hover over a topic to see its
summary.

Type in the field above the list to filter the topics by name or summary. The filter ignores case. If no
topic matches, the list shows `No match for "<text>"` and a **Clear filter** button, and the topic on
the right stays. If your topics have tags, **Tags** and the switch **A-Z** / **By tag** are next to
the field, see [Group by tag](/docs/get-started/dashboard.md#group-by-tag).

Click a topic to show it on the right. The list keeps its filter, its scroll position and its focus.
If the open topic shows the **Config** sub tab, the next topic shows it too, otherwise the first sub tab. With the
focus in the list, the arrow keys up and down move to the next topic and `Enter` opens it. If the
open topic is an instance of a template such as `sensors/{sensorId}/data`, the list marks the template.

## Metrics

The MQTT page starts with three tiles: **Messages**, **Topics** and **Last Message**. **Topics** is
the number of topics. **Last Message** shows the time of the latest message as relative time (for
example "2 minutes ago") with the absolute time below it, or `-` if there was no activity yet.

The values cover all MQTT clusters, and a value that doesn't exist yet shows `0`. They update with
[auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Topics and clients

Click a topic in the **Topics** list to open it. A topic with a template name such as
`sensors/{sensorId}/data` also lists its instances, the topics that received messages. The topic
view has two sub tabs: **Messages** shows the message log of this topic, **Config** shows the
message definition from the specification (name, title, summary, content type and the schema of
key and value). If the topic has operations, the Config tab starts with the **Operations** table with the
name, action and `mqtt` bindings of each operation. If the selected message has `mqtt` bindings, a
**Bindings** tab next to the schema tabs lists them, see [MQTT bindings](/docs/mqtt/bindings.md). The title of the topic has a star beside it that pins the topic.

Click a client in the **Clients** sub tab to open it. The header of the [client view](/docs/get-started/dashboard.md#detail-views)
shows the client id and the facts Cluster, Address, Broker and Protocol Version. Below it are the
messages the client published and its [requests](#client-request-log). If the client is gone, the view shows
`MQTT client "<id>" not found`.

A click on a server in the **Servers** sub tab opens the server view. Its header shows the cluster, the protocol
and the host, followed by the sections **Bindings** and **Tags** if the server has them.

## Message log

The message log lists the messages of your topics, newest first. It shows the messages that Mokapi
still keeps in memory.

| Column  | Content                                                                              |
|---------|--------------------------------------------------------------------------------------|
| Time    | Time of day, with month and day if it wasn't today. Hover over it to see the full date. |
| Message | The topic on the first line, the value below, each cut off if it's too long           |
| Cluster | The name of the cluster, only in the log of all clusters                             |

A failed message shows why in place of its value, in red. The line starts with `Rejected:` for a
[rejected message](#rejected-messages) and with `Script error:` if an event handler threw an error.
A message that doesn't match its schema shows the
[first violation](/docs/get-started/dashboard.md#validation-errors), for example
`Rejected: /celsius: invalid type, expected number but got string`.
Hover over the line to read a reason that is cut off. The
[overview](/docs/get-started/dashboard.md#what-counts-as-a-problem) counts problems the same way.

Until the first message arrives, the log shows **No messages yet**. If the log can't be loaded, it
shows the reason and a **Try again** button.

You find the log in these places:

- the **Messages** sub tab of an MQTT cluster
- the **Messages** sub tab of a topic, which shows only the messages of this topic. A click on a row opens the
  **Messages** sub tab of the cluster, filtered by the topic (chip `Topic: sensors/12345/data`), with the message on the right. See
  [Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service) for the way back, the chip and narrow windows.
- the view of a client, which shows only the messages this client published. The log is hidden if
  the client has no messages, no filter is active and **Only failed** is off.
- the MQTT page, which shows the log of all clusters
- `/dashboard/mqtt/log/<cluster>`, the log of one cluster, for example
  `/dashboard/mqtt/log/Sensor Service`
- `/dashboard/mqtt/log`, the log of all MQTT clusters

In the Messages sub tab, click the icon **Open as tab** beside **Pause** to open the log of this cluster in its own
dashboard tab. A click replaces the active tab or activates the tab if it's already open.
Ctrl+click, Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Messages" for the log of all
clusters and "`<cluster>` messages" for one cluster.

The Topics sub tab lists the topics only. Selecting tags there filters the list of topics, not the
message log.

<img src="/docs/mqtt/dashboard-message-log.png" width="700" alt="The Messages sub tab of an MQTT cluster with the message log on the left and the selected message with its value on the right" />

### Message details

Click a row to show the message on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is
highlighted. A failed
message has a box with status and full reason at the top. For a validation error, the box only says how many
there are. The details then show the topic
(a link to the topic) and the time. Messages
that were published with the retain flag also show a **Retained** badge. Below it are
the sub tabs:

| Sub tab | Content                                                                      |
|---------|------------------------------------------------------------------------------|
| Value   | The value of the message. This is the default.                               |
| Details | Client and content type, the MQTT 5 properties and the event handlers that ran for the message |
| Errors  | The [validation errors](/docs/get-started/dashboard.md#validation-errors) with their number. Only shown for a message that failed validation, which then opens on this sub tab until you pick another one. |

The top of the panel also shows the QoS of the message. The Details sub tab lists the MQTT 5
properties that are set (`contentType`, `payloadFormatIndicator`, `responseTopic`, `correlationData` and
`messageExpiryInterval`) in a **Properties** table. The table is hidden if the message has none.
The dashboard shows `correlationData` as text. If the bytes aren't valid UTF-8, the REST API adds
`correlationDataBase64` with the original bytes.

The client in Details links to the client view. For a message that a script published, it links
to the script file instead.

Click **Full details** to show the message in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the topic, QoS, Retain, the time, the client and the content type, a box
with the reason of a failed message (or the tables of its validation errors), and the sections **Event Handlers** (if a handler ran) and **Value**.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the messages of
the current page. The buttons are disabled at the first and last message of the page. Press
`Escape` to close the message and show the overview again. The keys are ignored while you type in an input or
a dialog is open.

The selected message is part of the address (`?message=<id>`). After a reload, the message opens
again, and you can copy the address to share the message with a colleague. Mokapi only keeps
a limited number of messages in memory. If Mokapi has dropped the message, the panel shows
"MQTT message not found".

In a window with little room (less than 760 px right of the sidebar), the message is shown in the full width and the button
back above it is called **Messages**, or `← sensors/12345/data` while the log is filtered by a topic. On a phone the time moves below the
message. The log of all clusters, the log of a client and the page that **Open as tab** leads to show the message in the
[detail panel](/docs/get-started/dashboard.md#detail-panel) beside the log.

<img src="/docs/mqtt/dashboard-message-log-panel.png" width="700" alt="The MQTT message log with the detail panel open on the Value sub tab" />

### Rejected messages

Mokapi rejects a message from a client that breaks the schema or the `mqtt` bindings, see
[Checks on client messages](/docs/mqtt/bindings.md#checks-on-client-messages), or that is published to
a topic without a channel. The message log still lists it. In place of the value, its row shows
`Rejected:` and the reason, for example
`Rejected: qos 2 exceeds binding qos 1 of operation publishReading`. Open the message to see the full
reason and the value. The message and operation still show if Mokapi could match a message of the
channel.

A rejected message has no actions, unless a handler changed it and the result no longer matches the
schema. A message to an unknown topic isn't counted in the message metrics.

### Filter messages

Click **Only failed** above the table to see just the failed messages. The number on the button
counts them and respects your other filters. If there are none, the log shows **Nothing failed** and
a **Show all messages** button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters that aren't active
yet:

| Field   | Description                                                     |
|---------|-----------------------------------------------------------------|
| Cluster | Only in the log of all clusters. Select one cluster.            |
| Topic   | The name of a topic. The input suggests the known topics.       |
| Client  | The client id of the publisher                                  |

Each filter takes a single value. A view doesn't offer the fields it already fixes: the log of a
cluster has no Cluster filter, the topic view has no Topic filter and the client view has no Client
filter.

Two cases to keep in mind:

- For a topic with a template name such as `sensors/{sensorId}/data`, the Topic filter takes the
  template name and matches the messages of all its instances. A concrete name like
  `sensors/12345/data` matches nothing.
- Messages that a script published, for example with [`publish()` from `mokapi/mqtt`](/docs/javascript-api/mokapi-mqtt/publish.md), have the
  client `mokapi-script`. Use it as the value of the Client filter to find them.

If no message matches, click **Clear filter** to remove all filters, including **Only failed**.
Mokapi saves the filters and **Only failed** in the browser, separately for the log of all clusters, for each
cluster, for each topic (and instance of a template topic) and for each client. It restores them
after a reload.

<img src="/docs/mqtt/dashboard-message-log-filter.png" width="700" alt="The MQTT message log with a Cluster filter chip and the open Topic popover" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a message without new ones pushing it down the table.
Click **Resume** to reload it at once. New messages appear on top while the log runs,
and the selected message stays selected.

## Client request log

The view of an MQTT client has two logs, **Messages** and **Connection and subscription requests**.
The second one lists the requests of this client, newest first. Each row shows the time, the type
(`Connect`, `Subscribe` or `Disconnect`) and a summary. A rejected CONNECT and a connection that
Mokapi closed show their reason on a second line, as in the message log. This log has no
**Only failed** button. Each row opens in a detail panel, in the same way as a message.

### Request details

Click a row to open the details of the request in the
[detail panel](/docs/get-started/dashboard.md#detail-panel). A failed request has a box with
status and reason at the top of the panel. Below it, the panel shows the type, for example `Connect`,
and the time. Then the panel has the sub tabs **Request**
(the default) and **Response**. A `Disconnect` request has no response, so the panel shows only
the Request sub tab. The sub tab stays the same when you select the next request.

Click **Full details** to show the request in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the type and the time,
followed by the sections **Request** and **Response**. A `Disconnect` has no **Response** section.
**Newer**, **Older**, the arrow keys and `Escape`
work as in the [message details](#message-details). If the panel covers the view, the button back to
it is called **Requests**.

The selected request is part of the address (`?request=<id>`). After a reload, the panel opens
again, and you can copy the address to share the request. If Mokapi has dropped the request, the
panel shows "MQTT request not found".

A rejected CONNECT shows its reason code and the error in the **Response** sub tab, for example
`last will is required by binding of server broker`. This also holds for MQTT 3.1.1 clients, which
get no CONNACK. A `Disconnect` with the reason code 149 (Packet too large) and the error
`packet size 2048 exceeds maximumPacketSize 1200 of server broker` shows that Mokapi closed the
connection because of `maximumPacketSize`, see
[Maximum packet size](/docs/mqtt/bindings.md#maximum-packet-size).

Two more `Disconnect` rows show why Mokapi ended a connection, see
[Connections and Sessions](/docs/mqtt/overview.md#connections-and-sessions):

| Reason code               | Error                                                   | Cause                                                    |
|---------------------------|---------------------------------------------------------|----------------------------------------------------------|
| 141 (Keep Alive timeout)  | `mqtt: keep alive timeout`                              | the client sent nothing within 1.5 times its keep alive  |
| 142 (Session taken over)  | `session of client 'sensor-1' taken over by a new connection` | a second client connected with the same client id  |

A connection that is simply lost has no row. A `Disconnect` that the client sent shows the reason code of
its packet. A clean session ends with its connection, so the client is no longer listed and its view
shows "MQTT client `<id>` not found". A client with a kept session stays listed after it disconnected.
The request log of the new session shows the row for 142.

A rejected CONNECT creates no session. Unless Mokapi already has a session with that client id, the
client view shows "MQTT client `<id>` not found". The
[overview](/docs/get-started/dashboard.md#overview) still lists the rejected connect with its reason.

A client view has two logs but only one panel: selecting a request closes the message panel and selecting a
message closes the request panel. **Pause** and **Resume** work as described in
[Pause the log](#pause-the-log) and also apply to the request log.

<img src="/docs/mqtt/dashboard-client-requests.png" width="700" alt="The view of an MQTT client with the Connection and subscription requests table and the detail panel on the Request sub tab" />

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
