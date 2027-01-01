---
title: Versioning and Compatibility
description: What stays compatible between Mokapi 1.x releases, what can change, how deprecations work and how to pin a version.
---
# Versioning and Compatibility

Since 1.0, Mokapi follows [Semantic Versioning](https://semver.org). A setup that works with 1.0 should keep
working with every later 1.x release, as long as it uses the stable parts below.

| Release | Example        | What it contains                                      |
|---------|----------------|-------------------------------------------------------|
| Patch   | 1.0.0 to 1.0.1 | Bug fixes                                             |
| Minor   | 1.0.0 to 1.1.0 | New features, new deprecations and bug fixes          |
| Major   | 1.x to 2.0.0   | Breaking changes and the removal of deprecated features |

## What is stable

A breaking change to one of these needs a new major version:

- **Startup configuration:** the documented [flags](/docs/configuration/static/cli-flags), their environment
  variables and the keys of the configuration file.
- **JavaScript API:** the documented [modules](/docs/javascript-api/overview.md), functions and parameters,
  including their TypeScript types.
- **Mokapi's own file formats:** the [mail](/docs/mail/overview.md) and [LDAP](/docs/ldap/overview.md)
  configuration, and how [patches](/docs/configuration/patching.md) are merged.
- **Validate endpoints:** `POST /api/services/http/validate` and `POST /api/services/websocket/validate` of the
  [Dashboard API](/docs/configuration/dashboard-api.md#validate-a-request-and-response). Responses can get new
  fields, so ignore fields you don't know.

OpenAPI, AsyncAPI and JSON Schema define their own formats. Mokapi follows these specifications, see
[Bug fixes](#bug-fixes).

## What can change in any release

- **Generated data:** new releases recognize more field names and generate other values. If a test needs an
  exact value, set it in a [script](/docs/javascript-api/overview.md).
- **Texts of errors and logs:** check the status code, not the message. In scripts, don't depend on whether an
  error is thrown as a string or as an `Error` object.
- **Dashboard:** its layout, its URLs and all endpoints of the Dashboard API that aren't listed above.
- **Lua scripts:** they aren't part of the documented API.

## Bug fixes

If Mokapi doesn't behave as its documentation or a specification says, that is a bug, and a minor or patch
release can fix it. Such a fix can affect you, for example when Mokapi starts to reject a request that it
wrongly accepted before. The [release notes](https://github.com/marle3003/mokapi/releases) list these changes.

## Deprecated features

A deprecated feature keeps working until the next major version. Mokapi logs a warning when you use it. These
are deprecated in 1.x and will be removed in 2.0:

| Deprecated | Use instead |
|------------|-------------|
| Flags with dots, e.g. `--providers.file.directory` | Dashes: `--providers-file-directory` |
| Environment variables with dots, e.g. `MOKAPI_Providers.File.Directory` | Underscores: `MOKAPI_PROVIDERS_FILE_DIRECTORY` |
| Mail configuration with `smtp: '1.0'` | The [`mail`](/docs/mail/overview.md) format |
| `partition`, `key`, `value` and `headers` directly in the arguments of `produce()` from `mokapi/kafka` | [`messages`](/docs/javascript-api/mokapi-kafka/produceargs.md), with `data` instead of `value` to keep the validation against the schema |

## Pin a version

In CI and in shared setups, use a fixed version and update it on purpose. The Docker tag `latest` always points
to the newest release, also after a new major version.

```bash tab=Docker
docker run -p 80:80 -p 8080:8080 mokapi/mokapi:1.0.0
```

```bash tab=NPM
npm install --save-dev --save-exact go-mokapi@1.0.0
```

## Upgrade from 0.x

Read the [release notes](https://github.com/marle3003/mokapi/releases) of 1.0 for the breaking changes. Then start
Mokapi and search the log for "deprecated", ignoring case, to find what you should replace before 2.0.
