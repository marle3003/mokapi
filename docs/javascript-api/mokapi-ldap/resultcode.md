---
title: ResultCode (mokapi/ldap)
description: LDAP result codes to use as status in LDAP event handlers, such as InvalidCredentials or InsufficientAccessRights.
---
# ResultCode

`ResultCode` contains LDAP result codes (RFC 4511) to use as `status` in the handlers of an
[LdapRouter](/docs/javascript-api/mokapi/app/ldap-router.md) or [`on('ldap')`](/docs/javascript-api/mokapi/on.md#event-ldap).
Plain numbers work as well.

| Name                     | Value | Description                                                                                  |
|--------------------------|-------|----------------------------------------------------------------------------------------------|
| Success                  | 0     | The operation completed successfully                                                         |
| OperationsError          | 1     | The operation wasn't in the expected order relative to other operations on the connection    |
| ProtocolError            | 2     | There was a problem with the client's use of the LDAP protocol                               |
| SizeLimitExceeded        | 4     | The search would return more entries than allowed                                            |
| CompareFalse             | 5     | The compare operation completed and the assertion is false                                   |
| CompareTrue              | 6     | The compare operation completed and the assertion is true                                    |
| AuthMethodNotSupported   | 7     | The requested authentication method isn't supported                                          |
| ConstraintViolation      | 19    | The operation violates a constraint of the directory, e.g. a value that isn't allowed        |
| NoSuchObject             | 32    | The target entry doesn't exist                                                               |
| InvalidCredentials       | 49    | The bind failed because the credentials are wrong                                            |
| InsufficientAccessRights | 50    | The client isn't allowed to perform the operation                                            |
| Busy                     | 51    | The server is too busy to process the operation                                              |
| Unavailable              | 52    | The server is shutting down or a component isn't available                                   |
| UnwillingToPerform       | 53    | The server refuses to perform the operation                                                  |
| ObjectClassViolation     | 65    | The operation violates the object class rules of the schema                                  |
| EntryAlreadyExists       | 68    | The entry to add already exists                                                              |
| CannotCancel             | 121   | The operation can't be canceled                                                              |

## Examples

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    app.api('Company LDAP').ldap().bind((req, res) => {
        if (req.dn === 'uid=locked,ou=people,dc=example,dc=com') {
            res.status = ResultCode.InvalidCredentials
            res.message = 'account locked'
        }
    })
}
```
