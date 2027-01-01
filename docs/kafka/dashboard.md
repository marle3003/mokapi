---
title: Analyze your mocked Kafka API in Dashboard
description: See the topics, consumer groups and clients of your mocked Kafka clusters in the dashboard, read produced messages and filter the log by topic or client.
---
# Analyze your mocked Kafka API in Dashboard

Every Kafka cluster that Mokapi mocks gets its own view in the dashboard: its topics, consumer
groups, clients and the messages that were produced to it. Use it to check that a message arrived,
to read its key, value and headers and to find the messages of one topic, partition or client.

## Overview of your mocked Kafka cluster

Mocked Kafka clusters are listed in the Kafka group of the sidebar. Click the entry to open the
view of the cluster in a tab.

The view has two sides. On the left are the header with the type and the name of the cluster, with
**Export** at the end, the sub tabs and the list of topics. On the right is the selected topic, or the
overview of the cluster while no topic is selected. The overview shows the description, the version and
the contact, and **Failed last**, the last 5 failed messages with their reason. A click on one opens it
in the **Messages** sub tab. See
[Service view](/docs/get-started/dashboard.md#service-view) for how the two sides, the keyboard and
narrow windows work.

**Export** downloads the cluster as an
[AsyncAPI specification](/docs/kafka/export-asyncapi.md). Select JSON or YAML, then click **Download** or copy the
URL, which has the form `/api/services/kafka/<cluster>/asyncapi.json`. The view has six sub
tabs. Switch between them with a click or with the arrow keys left and right, **Home** and **End**.
The first sub tab shows the number of its entries. If the left side is too narrow for all of them,
the row scrolls sideways.

| Sub tab  | Content                                                                              |
|----------|--------------------------------------------------------------------------------------|
| Topics   | The list of all topics with their number of messages. A click shows the topic on the right. This is the default. |
| Messages | The log of the messages for this cluster on the left and the selected message on the right, see [Message log](#message-log) |
| Groups   | The consumer groups with state, protocol, generation, last rebalancing and members   |
| Servers  | The brokers from the specification with name, host, description and tags            |
| Clients  | The clients that connected, with client id, address and software                    |
| Configs  | The files Mokapi loaded for this cluster, for example the specification and patches  |

Click the **Kafka** heading in the sidebar to open the Kafka page. It shows the
[metrics](#metrics), the list of all clusters and the log of all their messages.

The cluster list has the columns Name, Description, **Messages** and **Last**. **Last** shows only
the time for a message from today, month, day and time for an earlier day this year, and only the date
for an earlier year. Hover over the value to see the full timestamp. `never` means there was no
message yet.

If Mokapi can't load the cluster, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Topics list

Each topic is one line with its name and its number of messages. Unlike HTTP, the list shows no
failed count. A long name breaks after a `.` or `/` and isn't cut off. Hover over a topic to see its
summary.

Type in the field above the list to filter the topics by name or summary. The filter ignores case. If no
topic matches, the list shows `No match for "<text>"` and a **Clear filter** button, and the topic on
the right stays. If your topics have tags, **Tags** and the switch **A-Z** / **By tag** are next to
the field, see [Group by tag](/docs/get-started/dashboard.md#group-by-tag).

Click a topic to show it on the right. The list keeps its filter, its scroll position and its focus.
If the open topic shows the **Partitions** sub tab, the next topic shows it too, if it has it,
otherwise its first sub tab. With the focus in the list, the arrow keys up and down move to the next
topic and `Enter` opens it. If the open topic is an instance of a template such as
`shipments.{region}.updates`, the list marks the template.

## Metrics

The Kafka page starts with three tiles: **Messages**, **Consumer Lag** and **Last Message**.
**Consumer Lag** is the sum of the lag of all consumer groups, topics and partitions.
**Last Message** shows the time of the latest message as relative time (for example "2 minutes ago")
with the absolute time below it, or `-` if there was no activity yet.

The values cover all Kafka clusters, and a value that doesn't exist yet shows `0`. They update with
[auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Topics, groups and clients

Click a topic in the Topics sub tab to open it. The topic view has these sub tabs:

| Sub tab    | Content                                                                         |
|------------|---------------------------------------------------------------------------------|
| Messages   | The log of the messages of this topic. This is the default.                     |
| Partitions | For each partition the ID, start offset, offset and number of segments          |
| Groups     | The consumer groups of this topic, including their lag                          |
| Configs    | The message definition from the specification, such as content type and schemas |

For a topic with a template name such as `shipments.{region}.updates`, the view lists the topics
Mokapi created from the template. Select one to see its messages. The Partitions and Groups tabs
exist only for a concrete topic.

The views below a cluster share the layout of the other [detail views](/docs/get-started/dashboard.md#detail-views):
a header with the facts, then sections.

| View   | Header                                                              | Sections                                                                             |
|--------|---------------------------------------------------------------------|--------------------------------------------------------------------------------------|
| Topic  | Name with a star that pins the topic, title, summary and description from the specification | The sub tabs listed above                                                            |
| Group  | Cluster, State, Protocol, Generation and Last Rebalancing           | **Members** with address, client software and last heartbeat (a star marks the group leader), **Committed Offsets** with the committed offset and lag for each topic partition |
| Member | Group, Client and Heartbeat                                         | **Partitions** with topic, partition, committed offset and lag                       |
| Client | Address, Broker and Client Software                                 | **Groups**, then the [messages](#message-log) it produced and its [requests](#client-request-log) |
| Server | Cluster, Protocol and Host                                          | **Bindings** and **Tags**, if the server has them                                    |

A row of a table links to the view of its topic, group or member. If a group, member or client doesn't exist,
the view says so, for example `Kafka group "orders-consumer" not found`.

## Message log

The message log lists the messages of your topics, newest first. It shows the messages that Mokapi
still keeps in memory.

| Column  | Content                                                                              |
|---------|--------------------------------------------------------------------------------------|
| Time    | Time of day, with month and day if it wasn't today. Hover over it to see the full date. |
| Message | Topic and key on the first line, the value below, each cut off if it's too long       |
| Cluster | The name of the cluster, only in the log of all clusters                             |

A failed message shows why in place of its value, in red. The line starts with `Rejected:` for a
[rejected message](#rejected-messages) and with `Script error:` if an event handler threw an error.
A message that doesn't match its schema shows the
[first violation](/docs/get-started/dashboard.md#validation-errors), for example
`Rejected: /total: invalid type, expected number but got string (+1 more)`. A violation of the key or of a
header starts with `key` or `header <name>`.
Hover over the line to read a reason that is cut off. The
[overview](/docs/get-started/dashboard.md#what-counts-as-a-problem) counts problems the same way.

Until the first message arrives, the log shows **No messages yet**. If the log can't be loaded, it
shows the reason and a **Try again** button.

You find the log in these places:

- the **Messages** sub tab of a Kafka cluster
- the **Messages** tab of a topic, which shows only the messages of this topic. A click on a row opens the
  **Messages** sub tab of the cluster, filtered by the topic (chip `Topic: orders`), with the message on the right. See
  [Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service) for the way back, the chip and narrow windows.
- the view of a client, which shows only the messages this client produced. The log is hidden if
  the client has no messages, no filter is active and **Only failed** is off.
- the Kafka page, which you open with the **Kafka** heading of the sidebar. It shows the log of
  all clusters.
- `/dashboard/kafka/log/<cluster>`, the log of one cluster, for example
  `/dashboard/kafka/log/Orders`
- `/dashboard/kafka/log`, the log of all Kafka clusters

In the Messages sub tab, click the icon **Open as tab** beside **Pause** to open the log of this cluster in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Messages" for the log of all
clusters and "`<cluster>` messages" for one cluster.

Selecting tags in the Topics sub tab filters the list of topics, not the message log.

<img src="/docs/kafka/dashboard-message-log.png" width="700" alt="The Messages sub tab of a Kafka cluster with the message log on the left and the selected message with its value on the right" />

### Message details

Click a row to show the message on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is highlighted. A failed
message has a box with status and full reason at the top. For a validation error, the box only says how many
there are. The details then show the key, the topic (a link to
the topic), the offset, the partition and the time. Below it, there are the sub tabs:

| Sub tab | Content                                                                                      |
|---------|----------------------------------------------------------------------------------------------|
| Value   | The value of the message. This is the default.                                               |
| Headers | The headers of the message                                                                   |
| Details | Key type, client, content type and, if set, producer id, epoch and sequence number. Also the event handlers that ran for the message |
| Errors  | The [validation errors](/docs/get-started/dashboard.md#validation-errors) with their number. Only shown for a message that failed validation, which then opens on this sub tab until you pick another one. |

Click **Full details** to show the message in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the key, topic, offset,
partition, time, key type, client and content type, a box with the reason of a failed message (or the tables of its validation errors), and the
sections **Event Handlers** (if a handler ran), **Value** and **Headers**.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the messages of
the current page. The buttons are disabled at the first and last message of the page. Press
`Escape` to close the message and show the overview again. The keys are ignored while you type in an input or
a dialog is open.

The selected message is part of the address (`?message=<id>`). After a reload, the message opens
again, and you can copy the address to share the message with a colleague. Mokapi only keeps
a limited number of messages in memory. If Mokapi has dropped the message, the panel shows
"Kafka message not found".

In a window with little room (less than 760 px right of the sidebar), the message is shown in the full width and the button
back above it is called **Messages**, or `← orders` while the log is filtered by a topic. On a phone the log
hides the key and moves the time below the message. The log of all clusters, the log of a client and the page that
**Open as tab** leads to show the message in the [detail panel](/docs/get-started/dashboard.md#detail-panel) beside the log.

<img src="/docs/kafka/dashboard-message-log-panel.png" width="700" alt="The Kafka message log with the detail panel open on the Value sub tab" />

### Rejected messages

The log also lists messages that Mokapi refused. In place of the value, their row shows `Rejected:` and
the reason, for example `Rejected: unknown partition 5`. This happens if the message doesn't match its
schema, the topic or partition doesn't exist, the client id isn't allowed, or the producer id, epoch or
sequence number is wrong. A duplicate sequence number isn't listed, because the producer only retries a
message that Mokapi already stored.

Open the message to see the full reason and the value. A rejected message has no
offset. If handlers ran before Mokapi rejected it, the Details sub tab lists them. A rejected batch
gives one entry, for the record that failed, or for the first record if Mokapi refused the whole
batch. The message counts don't include rejected messages. A message to an unknown topic shows up
in the log of the cluster and of all clusters.

A producer that keeps retrying a rejected message can push older messages out of the log, because
they share the same [event store](/docs/configuration/static/cli-flags#event-store-default-size).

### Filter messages

Click **Only failed** above the table to see just the failed messages. The number on the button
counts them and respects your other filters. If there are none, the log shows **Nothing failed** and
a **Show all messages** button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters that aren't active
yet:

| Field     | Description                                                     |
|-----------|-----------------------------------------------------------------|
| Cluster   | Only in the log of all clusters. Select one cluster.            |
| Topic     | The name of a topic. The input suggests the known topics.       |
| Partition | The number of a partition                                       |
| Client    | The client id of the producer                                   |

Each filter takes a single value. A view doesn't offer the fields it already fixes: the log of a
cluster has no Cluster filter, the topic view has no Topic filter and the client view has no Client
filter.

Two cases to keep in mind:

- The Client filter doesn't match messages that a script produced without a client, for example
  with `produce()` from `mokapi/kafka`, because those messages have no client id.
- For a topic with a template name such as `shipments.{region}.updates`, the Topic filter takes the
  template name and matches the messages of all its instances.

If no message matches, click **Clear filter** to remove all filters, including **Only failed**.
Mokapi saves the filters and **Only failed** in the browser, separately for the log of all clusters, for each
cluster, for each topic (and instance of a template topic) and for each client. It restores them
after a reload.

<img src="/docs/kafka/dashboard-message-log-filter.png" width="700" alt="The Kafka message log with a Cluster filter chip and the open Partition popover" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a message without new ones pushing it down the table.
Click **Resume** to reload it at once. New messages appear on top while the log runs,
and the selected message stays selected.

## Client request log

The view of a Kafka client has two logs, **Messages** and **Requests**. **Requests** lists the
requests of this client for producer initialization, group coordination and offset resolution,
newest first. Each row shows the time, then the API key with its version and a summary below it. The
**Error** column has the error code of the response, or `None`. This log has no **Only failed**
button. Each row opens in a detail panel, in the same way as a message.

### Request details

Click a row to open the details of the request in the
[detail panel](/docs/get-started/dashboard.md#detail-panel). The top of the panel shows the
API key with its number, the version and the time. Below it, the panel has the sub tabs
**Request** (the default) and **Response**. The sub tab stays the same when you select the next
request.

Click **Full details** to show the request in the full view. A click replaces the active tab,
Ctrl+click, Cmd+click or middle click on **Full details** opens a new one. Ctrl+click, Cmd+click or
middle click on a row does the same without selecting the row. The full view has a header with the API key,
version and time, followed by the sections **Request** and **Response**. **Newer**, **Older**, the arrow keys
and `Escape` work as in the [message details](#message-details). If the panel covers the view, the
button back to it is called **Requests**.

The selected request is part of the address (`?request=<id>`). After a reload, the panel opens
again, and you can copy the address to share the request. If Mokapi has dropped the request, the
panel shows "Kafka request not found".

A client view has two logs but only one panel: selecting a request closes the message panel and selecting a
message closes the request panel. **Pause** and **Resume** work as described in
[Pause the log](#pause-the-log) and also apply to the request log.

<img src="/docs/kafka/dashboard-client-requests.png" width="700" alt="The view of a Kafka client with the Requests table and the detail panel on the Request sub tab" />

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
