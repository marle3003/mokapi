---
title: read( path )
description: Use read() from mokapi/file in a Mokapi script to load a file as a string, with relative paths resolved from the entry script, for example a JSON fixture.
---
# read( path )

Reads the file at the given path until EOF and returns its contents.

| Parameter | Type   | Description               |
|-----------|--------|---------------------------|
| path      | string | Path to the file to read  |

If the path is relative, Mokapi resolves it relative to the **entry script file**.

## Returns

| Type   | Description             |
|--------|-------------------------|
| string | The content of the file |

## Example Reading File

```javascript
import { read } from 'mokapi/file'

export default function() {
    const data = read('data.json')
    console.log(data)
}
```