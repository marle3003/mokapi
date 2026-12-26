---
title: Analyze your mocked LDAP API in Dashboard
description: The LDAP request log in the Mokapi dashboard lists requests to your mocked LDAP directory, shows each request next to the table and filters by operation.
---
# Analyze your mocked LDAP API in Dashboard

The dashboard shows the requests that clients sent to your mocked LDAP directory, with operation,
DN, status and duration. Use it to check that a bind or search arrived, to read its parameters and
the result, and to find the requests of one service or one operation.

## Overview of your mocked LDAP directory

Mocked LDAP services are listed in the LDAP group of the sidebar, with their number of requests.
Click a service to open its view in a tab.

The view has two sides. On the left are the header with the type and the name of the service, the three
sub tabs and the request log. On the right is the selected request, or the overview of the service while no
request is selected. The overview shows the description, the version and the contact, and **Failed last**, the
last 5 failed requests with their reason. A click on one opens it with the log on the left. See
[Service view](/docs/get-started/dashboard.md#service-view) for how the two sides and narrow windows work. Switch
between the sub tabs with a click or with the arrow keys left and right, **Home** and **End**:

| Sub tab  | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Requests | The log of the requests for this service on the left and the selected request on the right, see [Request log](#request-log). Default. |
| Servers  | The address of the LDAP server                                                   |
| Configs  | The files Mokapi loaded for this service                                         |

Click the **LDAP** heading in the sidebar to open the LDAP page. It shows the [metrics](#metrics),
the list of all LDAP services and the log of all their requests.

The service list has the columns Name, Description, **Requests** and **Last**. **Last** shows only
the time for a request from today, month, day and time for an earlier day this year, and only the
date for an earlier year. Hover over the value to see the full timestamp. `never` means there was no
request yet.

If Mokapi can't load the service, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Metrics

The LDAP page starts with three tiles: **Requests**, **Search Errors** and **Last Request**.
**Search Errors** counts the searches that ended with a result code other than `success`, for
example an invalid filter, the server size limit or a code set by a script. **Last Request** shows
the time of the latest request as relative time (for example "2 minutes ago") with the absolute time
below it, or `-` if there was no activity yet.

The values cover all LDAP services, and a value that doesn't exist yet shows `0`. They update with
[auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Request log

The request log lists the requests of your LDAP services, newest first. It shows the requests that
Mokapi still keeps in memory.

| Column   | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Time     | Time of day, with month and day if it wasn't today. Hover over it to see the full date. |
| Request  | Operation and DN on the first line. Below, the filter of a Search, the comparison of a Compare, the changes of a Modify or the new RDN of a ModifyDN. |
| Service  | The name of the service, only in the log of all services                         |
| Status   | The result code, for example `Success`, in red if the request failed because of it. `-` for Unbind. |
| Duration | For example `1 ms` or `1.2 s`                                                    |

A failed request shows its reason on the second line, in red. If an event handler threw an error, the
line starts with `Script error:`, also if the status is `Success`. A status that a script sets on
purpose isn't a failure, and neither are `NoSuchObject`, `CompareFalse` and `CompareTrue`, see
[What counts as a problem](/docs/get-started/dashboard.md#what-counts-as-a-problem).

Until the first request arrives, the log shows **No requests yet**. If the log can't be loaded, it
shows the reason and a **Try again** button.

You find the log in these places:

- the **Requests** sub tab of an LDAP service
- the LDAP page, which you open with the **LDAP** heading of the sidebar. It shows the log of all
  services.
- `/dashboard/ldap/log/<service>`, the log of one service, for example
  `/dashboard/ldap/log/HR Employee Directory`
- `/dashboard/ldap/log`, the log of all LDAP services

In the Requests sub tab, click the icon **Open as tab** beside **Pause** to open the log of this service in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Requests" for the log of all
services and "`<service>` requests" for one service.

<img src="/docs/ldap/dashboard-request-log.png" width="700" alt="The Requests sub tab of an LDAP service with the request log on the left and the selected Search request on the right" />

### Request details

Click a row to show the request on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is
highlighted. A failed request has a box with status and full reason at the top. Below it, the
details show:

- the operation, as a badge, followed by the filter of a Search, the name of a Bind or the DN of
  the other operations. An Unbind has no text.
- the status of the response
- the time

Below the head, the request has these sub tabs:

| Sub tab  | Content                                                                                      |
|----------|----------------------------------------------------------------------------------------------|
| Request  | The fields of the request. This is the default. Not shown for Unbind and Delete.              |
| Response | The results of a Search. Only shown for Search.                                               |
| Details  | The duration, and the event handlers that ran for the request.                                |

The sub tab stays the same when you select the next request, as long as the next request has it.
Otherwise the first sub tab is shown.

In the Response sub tab, click a result to open a dialog with its attributes.

If the response of a failed request has a message or a matched DN, the Details sub tab shows them
as **Message** and **Matched DN**. Requests without them, and an Unbind, which has no response,
show neither field. The Event Handlers section only appears if a handler ran for the request.

Click **Full details** to show the request in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on a row does the same without selecting the row. The full view has a header with the operation, the time, the status
and the duration, followed by the sections **Request**, **Event Handlers** (if a handler ran) and **Response**.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the requests of
the current page. The buttons are disabled at the first and last request of the page. Press
`Escape` to close the request and show the overview again. The keys are ignored while you type in an
input or a dialog is open.

The selected request is part of the address (`?request=<id>`). After a reload, the request opens
again, and you can copy the address to share the request with a colleague. Mokapi only keeps
a limited number of requests in memory. If Mokapi has dropped the request, the right side shows
"LDAP Request not found".

In a window with little room (less than 760 px right of the sidebar), the request is shown in the full width and the button
back above it is called **Requests**, see [Little room](/docs/get-started/dashboard.md#little-room). On a phone
the time moves below the request. A long status wraps between its words. The log of all services and the page that
**Open as tab** leads to show the request in the [detail panel](/docs/get-started/dashboard.md#detail-panel) beside the log.

<img src="/docs/ldap/dashboard-request-log-panel.png" width="700" alt="The LDAP request log with the detail panel open on the Request sub tab of a Bind" />
<img src="/docs/ldap/dashboard-search-response.png" width="700" alt="The detail panel of an LDAP Search on the Response sub tab with the attributes dialog of an entry" />

### Filter requests

Click **Only failed** above the table to see just the failed requests. The number on the button
counts them and respects your other filters. If there are none, the log shows **Nothing failed** and
a **Show all requests** button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters that aren't
active yet:

| Field     | Description                                                                                  |
|-----------|----------------------------------------------------------------------------------------------|
| Service   | Only in the log of all services. Select one service.                                         |
| Operation | Bind, Unbind, Search, Add, Modify, Delete, ModifyDN or Compare                               |

Each filter takes a single value. The log of a service doesn't offer the Service filter, because
it already fixes it.

If no request matches, click **Clear filter** to remove all filters, including **Only failed**.
Mokapi saves the filters and **Only failed** in the browser, separately for the log of all services
and for each service, and restores them after a reload.

<img src="/docs/ldap/dashboard-request-log-filter.png" width="700" alt="The LDAP request log with a Service filter chip and the open Operation popover" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a request without new ones pushing it down the table.
Click **Resume** to reload it at once. New requests appear on top while the log runs,
and the selected request stays selected.

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
