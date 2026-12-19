---
title: encoding( value, [encoding] )
description: Use marshal() in a Mokapi script to convert a JavaScript value into a string, for example JSON or XML, using a given content type.
---
# marshal( value, [encoding] )

Returns marshalled string representation of value (>= v0.9.7)

| Parameter           | Type   | Description           |
|---------------------|--------|-----------------------|
| value               | any    | The value to marshal  |
| encoding (optional) | object | Encoding information  |

## Error

Throws an exception if an error occurs during marshalling

## Example

```javascript
import { marshal } from 'mokapi'

export default function() {
    on('http', function(request, response) {
        response.body = marshal({username: 'foo'}) // {"username":"foo"}
        response.body = marshal({username: 'foo'}, {
            schema: {
                type: 'object',
                properties: {
                    username: {
                        type: 'string'
                    }
                }
            }
        }) // {"username":"foo"}
        response.body = marshal({username: 'foo'}, {
            schema: {
                type: 'object',
                xml: {name: 'user'}
            },
            contentType: 'application/json'
        }) // <user><username>foo</username></user>
    })
}
```