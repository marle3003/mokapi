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

If you delete a patch file while Mokapi is running, Mokapi removes only what that file added. The other files stay
in place, and a server that was defined only in the deleted file is stopped.

A relative `$ref` in a patch file is resolved against the patch file's own location, not the base file's, so a
patch can reference files next to it, e.g. `$ref: './schemas/pet.yml'`.

``` box=tip
Mokapi patches any configuration file even if the source comes from a different provider.
```

## Boolean flags

A boolean flag that is missing in the patch file keeps its value from the base file. Only an explicit
value in the patch changes it, so `false` overrides a `true` from the base. Which flags this covers is
described on the page of each specification.

## Patching Discriminators

| Type     | Discriminator |
|----------|---------------|
| OpenAPI  | *info.title*  |
| AsyncAPI | *info.title*  |
| SMTP     | *info.title*  |
| LDAP     | *info.title*  |

## AsyncAPI

AsyncAPI is used for Kafka and MQTT, so these rules apply to both. Mokapi merges servers, channels,
operations and components by key, so a patch file can add operations as well. Values such as the
`asyncapi` version, `id` and `defaultContentType` come from the first file.

A patch file without a server, for example one that only changes `info.description`, must sort after the
file that defines the server, such as `kafka.yaml` and `z-patch.yaml`. Mokapi ignores it otherwise.

The `messages` list of an operation in a patch file replaces the existing list, and `messages: []` leaves the
operation without messages. A patch without `messages` keeps the existing list.

## Protocol-specific rules

Some elements have their own merge rules:

- [Patching OpenAPI Specifications](/docs/http/patching.md): boolean flags such as `deprecated` and `security` requirements
- [Kafka Configuration](/docs/kafka/config.md#schema-validation): the schema validation flags of Kafka channel bindings

## Why use patches

When a new version of the original specification comes out, you replace the file and keep your patch files
as they are, so your changes survive the update. Patch files are small and separate from the original, which
keeps diffs in version control readable and lets several people keep their own patches without conflicts.
