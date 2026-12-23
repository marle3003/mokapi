---
title: fake( schema )
description: Use fake() or fakeAsync() from mokapi/faker in a Mokapi script to generate random test data that is valid against an OpenAPI or JSON Schema.
---
# fake( schema )

Generates a random value (a fake) that is valid against the given schema. Mokapi uses the same data generator
to build responses for your mocked APIs, so fake is useful whenever a script needs realistic test data.

`fakeAsync( schema )` takes the same argument and returns a `Promise` with the generated value. It reads the schema
when you call it, so an invalid schema throws an error at the call and changing the schema object afterwards doesn't
affect the result. An error while generating, such as a `minimum` greater than `maximum`, rejects the promise.

fake doesn't resolve `$ref`. A schema copied from the dashboard keeps the `$ref` next to the resolved fields, and
those fields define the value. A schema with only a `$ref` generates an arbitrary value.

| Parameter       | Type   | Description                                                                                                                                                 |
|-----------------|--------|-------------------------------------------------------------------------------------------------------------------------------------------------------------|
| schema          | object | [OpenAPI Schema](https://swagger.io/docs/specification/data-models/) or [JSON Schema](https://json-schema.org) object that describes the value to generate. |

## Returns

| Type | Description                                          |
|------|------------------------------------------------------|
| any  | A generated value that is valid against the schema.  |

## Examples

### Simple values

```javascript
import { fake } from 'mokapi/faker'

export default function() {
    console.log(fake({ type: 'string' }))
    console.log(fake({ type: 'number' }))
    console.log(fake({ type: 'string', format: 'date-time' }))
    console.log(fake({ type: 'string', pattern: '^\\d{3}-\\d{2}-\\d{4}$' })) // e.g. 123-45-6789
}
```

### Objects and arrays

Property names are used as hints, so a property called email receives an email address and firstname receives a first name.

```javascript
import { fake } from 'mokapi/faker'

export default function() {
    const user = fake({
        type: 'object',
        properties: {
            id: { type: 'integer', minimum: 1 },
            firstname: { type: 'string' },
            lastname: { type: 'string' },
            email: { type: 'string', format: 'email' },
            roles: {
                type: 'array',
                items: { type: 'string', enum: ['admin', 'editor', 'viewer'] },
                minItems: 1,
                maxItems: 2,
                uniqueItems: true
            }
        },
        required: ['id', 'firstname', 'lastname', 'email']
    })
    console.log(user)
}
```

### JSON inside a string

A string schema with a JSON `contentMediaType` and a `contentSchema` produces a string that contains JSON generated from `contentSchema`. The media type counts as JSON if its subtype is `json` or its suffix is `+json`, such as `application/json` or `application/vnd.api+json`. Parameters like `charset` are ignored.

```javascript
import { fake } from 'mokapi/faker'

export default function() {
    const payload = fake({
        type: 'string',
        contentMediaType: 'application/json',
        contentSchema: {
            type: 'object',
            properties: {
                id: { type: 'integer' }
            }
        }
    })
    console.log(payload) // {"id":42}
}
```

Properties appear in the order of the schema. `const`, `enum` and `examples` of the string schema take precedence over `contentSchema`. `contentSchema` itself takes precedence over property-name rules (a property named `email`, for example) and over `format` when choosing what to generate.

Mokapi uses `contentSchema` only to generate data and doesn't validate strings against it, because JSON Schema 2020-12 treats it as an annotation. `contentEncoding` (such as `base64`) isn't supported: if it is set, the string is generated as if there were no `contentSchema`.

The JSON string must still satisfy `pattern`, `minLength`, `maxLength` and asserted formats such as `email`. Mokapi retries a few times. If the JSON still doesn't fit, `fake()` fails with an error such as `generated JSON for contentSchema does not satisfy maxLength 50`.

### Generating data asynchronously

`fake()` blocks the script until the value is generated. `fakeAsync()` generates it in the background, so other
handlers of the same script keep running in the meantime. This helps with large values, for example a long list
of objects. Custom nodes added with [findByName()](./findbyname.md) are used by both.

```javascript
import { fakeAsync } from 'mokapi/faker'

export default async function() {
    const users = await fakeAsync({
        type: 'array',
        items: {
            type: 'object',
            properties: {
                firstname: { type: 'string' },
                email: { type: 'string', format: 'email' }
            }
        },
        minItems: 1000,
        maxItems: 1000
    })
    console.log(users.length) // 1000
}
```

## Customizing the generated data

The generator is built as a tree of nodes. You can change existing nodes or add your own to produce data that fits your business domain, for example addresses
from your own country or product names from your catalog. See [findByName( name )](./findbyname.md).