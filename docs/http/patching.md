---
title: Patching OpenAPI Specifications
description: How Mokapi merges OpenAPI patch files, including boolean flags such as deprecated, parameters and security requirements on operation and global level.
---
# Patching OpenAPI Specifications

A patch file changes an OpenAPI specification without editing the original. Mokapi merges all files
with the same `info.title`. How Mokapi picks and orders patch files is described in
[Configuration Patching](/docs/configuration/patching.md). This page covers the OpenAPI elements that
have their own merge rules.

## Boolean flags

A boolean flag that is missing in the patch file keeps its value from the base file. Only an explicit
value in the patch changes it, so `false` overrides a `true` from the base. This applies to
`deprecated`, `nullable`, `explode`, `allowReserved`, `requestBody.required`, `x-shuffleItems` and the
`xml` flags `wrapped` and `attribute`.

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

## Parameters

OpenAPI identifies a parameter by `name` and `in`. A parameter in a patch file changes the parameter of
the operation or path with the same `name` and `in`. If there is none, Mokapi adds the patch parameter.
This also happens if the patch parameter has no `in`, so always set `in` in a patch.

```yaml tab="Base Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets/{id}:
    get:
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: integer
```

```yaml tab="Patch Config"
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets/{id}:
    get:
      parameters:
        - name: id
          in: path
          description: The ID of the pet
```

```yaml tab=Result
openapi: 3.0.3
info:
  title: Petstore
paths:
  /pets/{id}:
    get:
      parameters:
        - name: id
          in: path
          description: The ID of the pet
          required: true
          schema:
            type: integer
```

With `in: query` in the patch, `GET /pets/{id}` would have two parameters: the path parameter `id`
and a new query parameter `id`.

## Security

A `security` list in a patch file replaces the existing list instead of adding alternatives. This works
on the operation level and on the global (top-level) level. An empty list (`security: []`) removes the
requirement. A patch without a `security` key keeps the existing one. Because patches are applied in
alphabetical order of their file names, the `security` of a later patch replaces the one of an
earlier file.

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
