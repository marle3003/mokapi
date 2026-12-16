---
title: env( name )
description: Use env() in a Mokapi script to read an environment variable, so API keys, URLs and other settings stay out of your mock code and specs.
---
# env( name )

Gets the value of an environment variable.

| Parameter | Type     | Description                          |
|-----------|----------|--------------------------------------|
| name      | string   | The name of the environment variable |

## Returns

| Type     | Description                           |
|----------|---------------------------------------|
| string   | The value of the environment variable |

## Example

```javascript
import { env } from 'mokapi'

export default function() {
    console.log(env('foo'))
}
```