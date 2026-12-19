---
title: Use Patches to add or override configurations.
description: Patch configuration changes for mocking needs, rather than changing the original contract.
---
# Configuration Patching

Mokapi allows you to modify configurations without altering the original files. This process is achieved through 
the use of patch files, which can add or modify configurations like server URLs or authentication tokens.
Patches are applied in alphabetical order based only on the filenames, not the full file path.

## Example Scenario

If you retrieve an OpenAPI spec from a library, but need to add a staging server, you can create a patch file 
that only contains the server URL change.

```yaml tab="Base Config"
openapi: 3.0.3
info:
  title: Swagger Petstore - OpenAPI 3.0
servers:
  - url: https://petstore3.swagger.io/api/v3
```

```yaml tab="Patch Config"
openapi: 3.0.3
info:
  title: Swagger Petstore - OpenAPI 3.0
servers:
  - url: http://localhost/petstore
```

After merging these configuration files, we get the following as result:

```yaml tab=Result
openapi: 3.0.3
info:
  title: Swagger Petstore - OpenAPI 3.0
servers:
  - url: https://petstore3.swagger.io/api/v3
  - url: http://localhost/petstore
```

This approach ensures that you can update configurations without modifying the original, keeping your integrations clean and easy to manage.

When Mokapi applies the changes, it tries to match each element to an element
in the existing configuration. If there is a match, Mokapi updates the existing element. If there is no match, Mokapi inserts a new element.

If you delete or change a patch file while Mokapi is running, Mokapi removes only what that file added. The other files stay
in place, and a server that was defined only in the deleted file is stopped.

A relative `$ref` in a patch file is resolved against the patch file's own location, not the base file's, so a
patch can reference files next to it, e.g. `$ref: './schemas/pet.yml'`.

``` box=tip
Mokapi patches any configuration file even if the source comes from a different provider.
```

## Patching boolean flags

A boolean flag that is missing in the patch file keeps its value from the base file. Only an explicit
value in the patch changes it, so `false` overrides a `true` from the base. This applies to flags such as
`deprecated`, `nullable`, `explode`, `allowReserved`, `requestBody.required` and the Kafka bindings `confluent.value.schema.validation` and
`confluent.key.schema.validation`.

```yaml tab="Base Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets:
    get:
      deprecated: true
```

```yaml tab="Patch Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets:
    get:
      deprecated: false
```

```yaml tab=Result
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets:
    get:
      deprecated: false
```

## Patching security

A `security` list in a patch file replaces the existing list instead of adding alternatives. This works
on the operation level and on the global (top-level) level. An empty list (`security: []`) removes the
requirement. A patch without a `security` key keeps the existing one. Because patches are applied in
alphabetical order of their file names (see the intro of this page), the `security` of a later patch
replaces the one of an earlier file.

```yaml tab="Base Config"
openapi: 3.0.3
info:
  title: Petstore
security:
  - apiKey: []
paths:
  /pets:
    get:
      security:
        - apiKey: []
```

```yaml tab="Patch Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets:
    get:
      security:
        - bearerAuth: []
```

```yaml tab=Result
openapi: 3.0.3
info:
  title: Petstore
security:
  - apiKey: []
paths:
  /pets:
    get:
      security:
        - bearerAuth: []
```

To make the operation public, apply a patch with `security: []` to the same Base Config:

```yaml tab="Patch Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets:
    get:
      security: []
```

```yaml tab=Result
openapi: 3.0.3
info:
  title: Petstore
security:
  - apiKey: []
paths:
  /pets:
    get:
      security: []
```

The global `security` stays, but `GET /pets` no longer requires a scheme. See
[Mocking OpenAPI Security Schemes](/docs/http/security.md) for how Mokapi evaluates the requirement.

## Patching Discriminators

| Type     | Discriminator |
|----------|---------------|
| OpenAPI  | *info.title*  |
| AsyncAPI | *info.title*  |
| SMTP     | *info.title*  |
| LDAP     | *info.title*  |

For AsyncAPI, Mokapi merges servers, channels, operations and components by key, so a patch file can add
operations as well. Values such as the `asyncapi` version, `id` and `defaultContentType` come from the first file.
The `messages` list of an operation in a patch file replaces the existing list, and `messages: []` leaves the
operation without messages. A patch without `messages` keeps the existing list.

## Benefits

- <p><strong>Update Without Disruption:</strong><br />Easily upgrade to new versions of configurations while preserving your custom changes.</p>
- <p><strong>Version Control Friendly:</strong><br />Simplifies collaboration by allowing multiple users to apply patches without conflicts.