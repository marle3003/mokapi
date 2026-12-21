---
title: SMTP Quick Start
description: Send and inspect fake emails locally using Mokapi as a mock SMTP server.
---
# SMTP Quick Start

Run Mokapi as a fake SMTP server for testing and development. Mokapi keeps every mail it receives, so no real
emails are sent and no real users get spammed.

## 1. Define a Mail Server Configuration

Start by creating a configuration file named `smtp.yaml`. This file defines a basic mock SMTP server.

```yaml
mail: '1.0'
info:
  title: Mokapi's Mail Server
servers:
  smtp:
    host: localhost:2525
    protocol: smtp
```

This configuration instructs Mokapi to start an SMTP server on port 2525. Port 25 works as well, but most
systems only allow it with elevated privileges.

## 2. Start Mokapi

Run Mokapi with your configuration:

```
mokapi smtp.yaml
```

Mokapi will start both:
- The fake SMTP server (as defined in your config)
- The Dashboard at [http://localhost:8080](http://localhost:8080)

You can now send test emails and inspect them in real time through the web interface.

## 3. Send a Test Email

Any SMTP client can send to Mokapi. With curl, write the mail to a file `mail.txt`:

```
From: bob@example.com
To: alice@example.com
Subject: Hello from curl

Mokapi received this mail.
```

Send it to the SMTP server:

```bash
curl smtp://localhost:2525 --mail-from bob@example.com --mail-rcpt alice@example.com --upload-file mail.txt
```

In your app, point the SMTP client to host `localhost` and port `2525`.

## 4. View the Message in the Dashboard

Open [http://localhost:8080](http://localhost:8080) and click the mail service **Mokapi's Mail Server** in the
Mail group of the sidebar. The **Mails** tab lists the mail. Click it to see its content and headers, see
[Analyze your mocked Mail API in Dashboard](/docs/mail/dashboard.md).

## What's Next?

- [Test email workflows with Playwright and Mokapi](/resources/blogs/testing-email-workflows-with-playwright-and-mokapi)
- [Add recipient rules](/docs/mail/rules.md) to allow or deny specific domains
- [Patch the config](/docs/configuration/patching.md) to test different scenarios
- [Send, change and answer mails with scripts](/docs/mail/scripting.md)
