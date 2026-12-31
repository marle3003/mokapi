---
title: Dynamic Configuration
description: How Mokapi reads specifications, scripts and data files from providers, recognizes their type and reloads them when they change.
---
# Dynamic Configuration

Dynamic configuration is everything Mokapi mocks: OpenAPI, AsyncAPI, LDAP and mail
specifications, the scripts that extend them, and data files those scripts read.
Mokapi reloads it while it runs, so you don't restart it after an edit.

The startup options, such as ports, log level or provider settings, are the static
configuration. They are read once and a change needs a restart. See
[Configuration](/docs/configuration/overview.md) for those and the
[CLI Flags](/docs/configuration/static/cli-flags) for the full list.

## Providers

A provider reads dynamic configuration from a source and reports changes.

- [File](/docs/configuration/dynamic/file.md) reads files and directories and watches them for changes.
- [HTTP](/docs/configuration/dynamic/http.md) downloads files from a URL and checks it again every 3 minutes by default (`pollInterval`).
- [Git](/docs/configuration/dynamic/git.md) clones a repository and pulls it every 3 minutes by default (`pullInterval`).
- [NPM](/docs/configuration/dynamic/npm.md) reads files from a package in a `node_modules` folder.

You can combine providers. Files from different providers describing the same API are
[merged](#several-files-for-one-api).

## How Mokapi recognizes a file

Mokapi first parses the file by its extension. `.yml` and `.yaml` are parsed as YAML,
`.json` as JSON. `.js`, `.cjs`, `.mjs`, `.ts`, `.lua` and `.ldif` are kept as text. A file with any
other extension is tried as JSON, then as YAML, and kept as text if both fail. A trailing
`.tmpl` is removed first and the content is rendered as a template, so `api.yaml.tmpl` is
parsed as YAML.

Parsed JSON and YAML files are then identified by a top-level key:

| Key        | Type                                        |
|------------|---------------------------------------------|
| `openapi`  | OpenAPI                                     |
| `swagger`  | Swagger 2.0                                 |
| `asyncapi` | AsyncAPI, version 2 or 3                    |
| `ldap`     | LDAP                                        |
| `mail`     | Mail (SMTP and IMAP)                        |
| `smtp`     | Mail, deprecated format                     |

The `smtp` format is converted on load and logs a deprecation warning. Use `mail` for new
configuration, see [Mail](/docs/mail/overview.md).

The position of the key doesn't matter. The value of `ldap`, `mail` and `smtp` must be the version
`1.0`, so a data file with `"mail": "bob@example.com"` isn't taken for a mail configuration.

A file without one of these keys is still loaded, but Mokapi doesn't mock anything from it.
It's available as data, for example for a `$ref` or for [`open()`](/docs/javascript-api/open.md) in a script.

Mokapi starts a script when its extension is `.js`, `.cjs`, `.mjs`, `.ts` or `.lua`. Any other
text file is not executed.

## Reloading

The file provider collects file system events for one second and then processes them together.
For a changed file, Mokapi reads it again and skips it if the content is identical. Otherwise it
logs `reloading <file>`, parses the file again and updates the mock. Scripts run again from the
start.

If the new content of a specification or data file doesn't parse or fails validation, Mokapi
logs the error and keeps the last working version. Fix the file and save it again. A specification
that's already broken at startup has no such version, so Mokapi doesn't mock it.

A script has no last working version, because Mokapi stops the old one before it runs the new one.
If the new version fails while it's loaded, only what it registered before the error is active:
those event handlers answer, the ones further down don't exist. This also happens when a data file
that the script imports or reads with `open()` during loading breaks. The script runs again and
fails at that point.

If you delete a file, Mokapi removes what it contributed. A server that was defined only in that file
stops, and a script stops with all its event handlers and jobs. The HTTP provider only detects changed
content, so it doesn't report a file that is no longer available.

## References between files

A `$ref` to another file, a script that imports a module with `import` or `require`,
and a file that a script reads with `open()` all link the two files. Mokapi watches the
referenced file too, even when it's outside the directory you passed to the file provider.
When it changes, Mokapi parses every file that uses it again, resolves all references
against the new content and updates the mock. If a script imports the file, the script runs again.

Files can refer to each other, and a file can refer to itself by its own name. For example,
`Pet.yaml` has an `owner` and `Owner.yaml` has a list of `pets`:

```yaml tab=Pet.yaml
type: object
properties:
  name:
    type: string
  owner:
    $ref: './Owner.yaml'
```

```yaml tab=Owner.yaml
type: object
properties:
  name:
    type: string
  pets:
    type: array
    items:
      $ref: './Pet.yaml'
```

Mokapi validates requests and messages at every level, so a wrong `name` is also reported for the
owner of a pet of an owner.

A `$ref` can also point to a name in a shared file. Such a file doesn't need an `openapi` header,
its top-level names are the targets. It can hold different kinds, here a schema and a parameter:

```yaml tab=api.yaml
openapi: 3.0.1
info:
  title: Pet API
  version: '1.0'
paths:
  /pets:
    get:
      parameters:
        - $ref: './shared.yaml#/Limit'
      responses:
        '200':
          description: A list of pets
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: './shared.yaml#/Pet'
```

```yaml tab=shared.yaml
Pet:
  type: object
  properties:
    name:
      type: string
Limit:
  name: limit
  in: query
  schema:
    type: integer
```

Inside `shared.yaml` you can refer to the other names, for example with `#/Pet`. In a file with a
header, a reference only finds names its specification defines: `#/components/schemas/Pet` works in an
OpenAPI file, `#/Pet` fails.

A reference can be a relative path or a URL. Mokapi reads it with the provider for its scheme
(`file`, `http`, `https`, `npm` or `git+https`). Any other scheme, such as `git://`, fails with
`unsupported scheme`. See [GIT](/docs/configuration/dynamic/git.md#referencing-repository-files)
for `git+https` URLs.

If the referenced file is deleted, the referencing file is parsed again as well.

## Several files for one API

If several files describe the same API, Mokapi merges them into one mock. Files are applied in
alphabetical order of their file names, so a patch can add servers or override single values
without changing the original. See [Patching](/docs/configuration/patching.md).

## Example

A directory with an OpenAPI specification and a script:

``` box=tree title="mocks"
mocks/
├── petstore.yaml
└── petstore.js
```

```bash
mokapi ./mocks
```

Mokapi reads both files and starts the script. Change a response in `petstore.yaml` and save.
After about a second, the log shows `reloading` for that file, and the next request returns the
new response. If you save `petstore.js`, the script runs again with its new code.

By default, Mokapi skips files and directories whose name starts with `_`, see
[`--providers-file-skip-prefix`](/docs/configuration/static/cli-flags#providers-file-skip-prefix).

## Dashboard

The [Configs](/docs/get-started/dashboard.md#configs) page of the dashboard lists the files that Mokapi
uses:

- OpenAPI, AsyncAPI, LDAP and mail specifications, and LDIF files
- scripts that import `mokapi` or whose default function ran, and every playground script
- files that one of these references, imports or opens

Other files in your directories, such as a README, aren't listed. A specification that can't be
parsed is listed if Mokapi still finds its top-level key, for example `openapi`. A file that failed to
load is shown at the top with its reason, see [Configs](/docs/get-started/dashboard.md#configs). The reason
is also in the log and in the [Dashboard API](/docs/configuration/dashboard-api.md#configs).

The **Configs** tab of an API shows the files that Mokapi merged into it.
