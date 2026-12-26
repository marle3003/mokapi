---
title: Analyze your mocked Mail API in Dashboard
description: See the mailboxes of your mocked mail services in the dashboard, read the mails Mokapi received, including attachments, and find out why a mail was rejected.
---
# Analyze your mocked Mail API in Dashboard

The dashboard shows the mails that clients sent to your mocked SMTP server, with subject, sender,
recipients, status and duration. Use it to check that a mail arrived, to read its body and
attachments, and to find out why a mail was rejected.

## Overview of your mocked mail service

Mocked mail services are listed in the Mail group of the sidebar, with their number of mails. Click
the entry to open the view of the service in a tab.

The view has two sides. On the left are the header with the type and the name of the service, the sub
tabs and the list of mailboxes. On the right is the selected mailbox, or the overview of the service
while no mailbox is selected. The overview shows the description, the version and the contact, and
**Failed last**, the last 5 failed mails with their reason. A click on one opens it in the **Mails**
sub tab. See [Service view](/docs/get-started/dashboard.md#service-view) for how the two sides, the
keyboard and narrow windows work.

The view has these sub tabs. Switch between them with a click or with the arrow keys
left and right, **Home** and **End**. **Mailboxes** shows the number of mailboxes. If the left side is
too narrow for all of them, the row scrolls sideways.

| Sub tab   | Content                                                                              |
|-----------|--------------------------------------------------------------------------------------|
| Mailboxes | The list of the mailboxes with their number of mails. A click shows the mailbox on the right. Default. |
| Mails     | The log of the mails for this service on the left and the selected mail on the right, see [Mail log](#mail-log) |
| Servers   | Name, host, protocol and description of the servers of the service                   |
| Rules     | The [rules](/docs/mail/rules.md) of the service. Only shown if the service has rules. |
| Settings  | The settings of the service                                                          |
| Configs   | The files Mokapi loaded for this service                                             |

Click the **Mail** heading in the sidebar to open the Mail page. It shows the [metrics](#metrics),
the list of all mail services and the log of all their mails.

The service list has the columns Name, Description, **Messages** and **Last**. **Last** shows only
the time for a mail from today, month, day and time for an earlier day this year, and only the date
for an earlier year. Hover over the value to see the full timestamp. `never` means there was no mail
yet.

If Mokapi can't load the service, the view shows a message with a **Try again** button, see
[Service not found or not loaded](/docs/get-started/dashboard.md#service-not-found-or-not-loaded).

## Mailboxes list

Each mailbox is one line with its name and its number of mails. Hover over a mailbox to see its
description. A long name breaks after a `.` and isn't cut off. Type in the field above the list to
filter the mailboxes by name or description. The filter ignores case. If no mailbox matches, the list
shows `No match for "<text>"` and a **Clear filter** button, and the mailbox on the right stays.
Mailboxes have no tags.

Click a mailbox to show it on the right. The list keeps its filter, its scroll position and its focus.
With the focus in the list, the arrow keys up and down move to the next mailbox and `Enter` opens it.

## Metrics

The Mail page starts with three tiles: **Mails**, **Mailboxes** and **Last Mail**. **Mailboxes** is
the number of mailboxes. **Last Mail** shows the time of the latest mail as relative time (for
example "2 minutes ago") with the absolute time below it, or `-` if there was no activity yet.

The values cover all mail services, and a value that doesn't exist yet shows `0`. They update with
[auto refresh](/docs/get-started/dashboard.md#auto-refresh).

## Mailbox view

Click a mailbox in the **Mailboxes** list to open it. The header of the
[detail view](/docs/get-started/dashboard.md#detail-views) shows the name of the mailbox, its username,
password and description. Below it are the sections **Folders** and **Mails**, which lists the mails with
subject, From, To and date. If the mailbox doesn't exist, the view shows `Mailbox "<name>" not found`.

Click a mail to open it in the [mail view](#mail-view), in the full width. The mails of a mailbox don't include
rejected mails. Unlike the rows of the other logs, they don't open the **Mails** log with the mail on the right,
because a mailbox lists stored mails and not log events.

## Mail view

The header of the mail view shows the subject, the service, the date and the addresses (From, To, Cc and
Bcc) of a mail. Below it follow its body, its attachments (if it has any) and technical details: content type,
encoding, Message-ID and In-Reply-To. A click on the In-Reply-To value opens that mail.

A mail with an HTML body is rendered as HTML. Use the sun or moon icon at the top right of the body
to switch between a light and a dark background. Mokapi remembers your choice in the browser. Click
an attachment to download it. If Mokapi doesn't have the mail, the view shows "Mail not found".

## Mail log

The mail log lists the mails of your mail services, newest first. It shows the mails that Mokapi
still keeps in memory.

| Column   | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| Time     | Time of day, with month and day if it wasn't today. Hover over it to see the full date. |
| Mail     | The subject on the first line, sender and recipients below, for example `alice@mokapi.io → bob@mokapi.io`. A mail without a subject shows `no subject`. |
| Service  | The name of the service, only in the log of all services                         |
| Status   | `Accepted` or `Rejected`, the latter in red                                      |
| Duration | For example `15 ms` or `1.2 s`                                                   |

A failed mail shows why in place of sender and recipients, in red. For a rejected mail that is the
error message. If an event handler threw an error, the line starts with `Script error:`, even though
the status is `Accepted`. Hover over the line to read a reason that is cut off.

The log is always shown. Until the first mail arrives, it shows **No mails yet**. If it can't be loaded,
it shows the reason and a **Try again** button. The count of a service in the sidebar and the **Mails**
tile don't include rejected mails.

You find the log in these places:

- the **Mails** sub tab of a mail service. The sub tabs of a service are **Mailboxes** (the
  default), **Mails**, **Servers**, **Rules** (only if the service has rules), **Settings** and
  **Configs**.
- the Mail page, which you open with the **Mail** heading of the sidebar. It shows the log of all
  services.
- `/dashboard/mail/log/<service>`, the log of one service, for example
  `/dashboard/mail/log/Mail Server`
- `/dashboard/mail/log`, the log of all mail services

In the Mails sub tab, click the icon **Open as tab** beside **Pause** to open the log of this service in its own dashboard
tab. A click replaces the active tab or activates the tab if it's already open. Ctrl+click,
Cmd+click or middle click opens a new tab. Click the star in the tab to pin the log, so it's
always in the **Pinned** section of the sidebar. The tab shows "Mails" for the log of all
services and "`<service>` mails" for one service.

<img src="/docs/mail/dashboard-mail-log.png" width="700" alt="The Mails sub tab of a mail service with the mail log on the left and the selected mail with its body on the right" />

### Rejected mails

The log also lists mails that the server rejected, for example an unknown mailbox, too many
recipients, a failed authentication or a rule. Their status is `Rejected` and the error message is
below the subject. A mail counts as rejected when its event has an error.

A rejected mail often has no subject, and sometimes no sender or recipients, because the server
rejected it before it received them. The log shows `no subject` then, and the details show `-` for a
missing value. A rejected mail has no link to the [mail view](#mail-view), because there is no mail
to open. A click on its row selects it.

A [rule](/docs/mail/rules.md) that rejects a mail after the server received its content (in the
DATA command) gives one **Rejected** row with the subject. Mokapi doesn't store the mail, so there
is no body to read. If the `rejectResponse` of the rule has no `message`, the error reads
`rejected with status <code>`.

A rule on the sender or a recipient rejects the mail earlier, in the MAIL FROM or RCPT TO command,
before the server receives the content. That gives a **Rejected** row without a subject.

### Mail details

Click a row to show the mail on the right, see
[Logs of a service](/docs/get-started/dashboard.md#logs-of-a-service). The selected row is highlighted.
A failed mail has a box with status and full reason at the top. Below it, the details show:

- the subject
- the time
- the status, as a badge
- From and To

Below the head, the mail has these sub tabs:

| Sub tab     | Content                                                                                       |
|-------------|-----------------------------------------------------------------------------------------------|
| Body        | The body of the mail. This is the default.                                                    |
| Attachments | The attachments of the mail. Only shown if the mail has attachments.                          |
| Details     | Service, duration, Cc, Bcc, content type, encoding, Message-ID and In-Reply-To.               |

The Details sub tab also lists the **Event Handlers** that ran for the mail, if there were any.

A rejected mail has only the Details sub tab, with the service and the duration. The sub tab stays
the same when you select the next mail, as long as the next mail has it. Otherwise the first sub tab
is shown.

Mokapi keeps the mails in the mailbox store, which can be smaller than the log. If a mail is no
longer in the store, for example because it was deleted, the head and the Details sub tab still
show what the event knows. The Body sub tab shows "Mail content is no longer available".

If Mokapi can't load the content because of an error, the sub tabs Body and Details show "Mail content could not
be loaded" with the reason and a **Try again** button.

Click **Full details** to show the mail in the full view. A click replaces the active tab,
Ctrl+click or Cmd+click on **Full details** opens a new one. Ctrl+click, Cmd+click or middle click
on an accepted row does the same without selecting the row. A rejected mail has no **Full details**
link. The full view doesn't show the event handlers.

Click **Newer** and **Older**, or press the arrow keys up and down, to step through the mails of the
current page. The buttons are disabled at the first and last mail of the page. Press
`Escape` to close the mail and show the overview again. The keys are ignored while you type in an input or
a dialog is open.

The selected mail is part of the address (`?message=<id>`). After a reload, the mail opens
again, and you can copy the address to share the mail with a colleague. Mokapi only keeps
a limited number of events in memory. If Mokapi has dropped the event, the right side shows
"Mail not found".

In a window with little room (less than 760 px right of the sidebar), the mail is shown in the full width and the button
back above it is called **Mails**, see [Little room](/docs/get-started/dashboard.md#little-room). On a phone
the time moves below the mail. The log of all services and the page that **Open as tab** leads to show the mail in the
[detail panel](/docs/get-started/dashboard.md#detail-panel) beside the log.

<img src="/docs/mail/dashboard-mail-log-panel.png" width="700" alt="The mail log with the detail panel open on the Body sub tab" />
<img src="/docs/mail/dashboard-mail-rejected.png" width="700" alt="The detail panel of a rejected mail on the Details sub tab, showing that the sender domain spam.example is blocked" />

### Filter mails

Click **Only failed** above the table to see just the failed mails: rejected ones and those with a
script error. The number on the button counts them and respects the Service filter. If there are
none, the log shows **Nothing failed** and a **Show all mails** button.

Active filters are shown as chips above the table. Click a chip to change its value in a popover,
click the x of a chip to remove the filter. **+ Add filter** lists the filters
that aren't active yet:

| Field   | Description                                          |
|---------|------------------------------------------------------|
| Service | Only in the log of all services. Select one service. |

The Service filter takes a single value. The log of a service doesn't offer the Service filter, because
it already fixes it. Subject, From, To and status aren't available as filters.

If no mail matches, click **Clear filter** to remove the filter and **Only failed**. Mokapi saves
both in the browser, separately for the log of all services and for each service, and restores them
after a reload.

<img src="/docs/mail/dashboard-mail-log-filter.png" width="700" alt="The mail log with the open Service popover of a filter chip" />

### Pause the log

While [auto refresh](/docs/get-started/dashboard.md#auto-refresh) is on, click **Pause** to stop
reloading the log, for example to read a mail without new ones pushing it down the table.
Click **Resume** to reload it at once. New mails appear on top while the log runs,
and the selected mail stays selected.

See [Using Mokapi Dashboard](/docs/get-started/dashboard.md) for tabs, Pinned and the other
parts of the layout.
