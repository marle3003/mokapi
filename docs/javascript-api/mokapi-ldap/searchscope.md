---
title: SearchScope (mokapi/ldap)
description: The scope values of an LDAP search request, base object, single level and whole subtree.
---
# SearchScope

`SearchScope` contains the values of `scope` in a search request. Use it to compare the scope
of a request in a [search handler](/docs/javascript-api/mokapi/app/ldap-router.md) or in
[`on('ldap')`](/docs/javascript-api/mokapi/on.md#event-ldap).

| Name         | Value | Description                                                              |
|--------------|-------|--------------------------------------------------------------------------|
| BaseObject   | 0     | Only the entry specified as the search base                              |
| SingleLevel  | 1     | Only the immediate children of the search base                           |
| WholeSubtree | 2     | The search base and all of its subordinates to any depth                 |

## Examples

```javascript
import { app } from 'mokapi'
import { SearchScope } from 'mokapi/ldap'

export default function() {
    app.ldap().search((req) => {
        if (req.scope === SearchScope.WholeSubtree) {
            console.log(`subtree search below ${req.baseDN}`)
        }
    })
}
```
