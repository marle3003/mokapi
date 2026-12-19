---
title: open( filePath, [args] )
description: Use open() in a Mokapi script to read a file or URL as a string. The script reloads when the file changes, so mock data edits apply right away.
---
# open( filePath, [args] )

Reads the entire contents of an existing file.

``` box=tip
`open()` uses Mokapi's providers to access a file. If the file changes, the script automatically reloads and executes again.
```

## Parameters

| Name            | Type   | Description                                                        |
|-----------------|--------|--------------------------------------------------------------------|
| filePath        | string | The path to the file, absolute or relative, as file path or as URL |
| args (optional) | object | Args object containing additional arguments                        |

## Args

| Name       | Type   | Description                                                                                              |
|------------|--------|----------------------------------------------------------------------------------------------------------|
| as         | string | By default contents of the file are read as `string`. With `binary` the file is read as binary. With `resolved` Mokapi returns the parsed configuration as an object with all `$ref` references resolved. |

## Returns

| Type                | Description               |
|---------------------|---------------------------|
| string &#124; array &#124; object | The contents of the file. With `resolved`, the parsed configuration as an object. |

## Example Reading JSON File

``` box=tip url=[See Modules](/docs/javascript-api/modules.md)
JSON files can also be imported directly.
```

```json tab=orders.json
[
  {
    "orderId": 1234512345,
    "customer": "Alice",
    "items": [
      {
        "itemId": 768, 
        "quantity": 3
      }
    ]
  }
]
```

```javascript
export default function() {
    const orders = JSON.parse(open('./orders.json'))
    console.log(orders[0].orderId)
}
```

## Example: Reading a Binary File

```javascript
export default function() {
    const image = open('./image.png', { as: 'binary' })
}
```

## Example: Reading a Resolved Specification

With `as: 'resolved'`, Mokapi parses the file as a specification and resolves its references.
Circular references are replaced by `{ description: 'circular reference' }`.

```javascript
export default function() {
    const api = open('./openapi.yaml', { as: 'resolved' })
    console.log(api.info.title)
}
```

## Example: Reading from an HTTP Resource

```javascript
import { parse } from 'mokapi/yaml'

export default function() {
    const data = open('https://raw.githubusercontent.com/marle3003/mokapi/master/examples/openapi/users.yaml')
    const api = parse(data)
    console.log(api.info.title)
}
```

## Example: Reading from a Git Repository

Use a `git+https` URL to read a file from a Git repository. The `file` parameter is required,
`ref` selects a branch. See [GIT](/docs/configuration/dynamic/git.md#referencing-repository-files).

```javascript
export default function() {
    const users = JSON.parse(open('git+https://github.com/PATH-TO/REPOSITORY?ref=main&file=data/users.json'))
    console.log(users.length)
}
```
