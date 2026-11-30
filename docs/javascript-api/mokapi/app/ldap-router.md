---
title: LdapRouter
description: Handle LDAP bind, search, compare, add, modify, delete and modify DN requests per LDAP API and DN subtree, and reject changes from a script.
---
# LdapRouter

`LdapRouter` registers handlers for the requests of an LDAP API, per operation and per DN
subtree. Get one via `app.ldap()` or `app.api('My API').ldap()`.

For examples of what you can do with it, see [Scripting LDAP with Mokapi](/docs/ldap/scripting.md).

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    const people = app.api('Company LDAP').ldap()
        .dn('ou=people,dc=example,dc=com')

    // the directory accepts the password, the script doesn't
    people.bind((req, res) => {
        if (req.dn === 'uid=locked,ou=people,dc=example,dc=com') {
            res.status = ResultCode.InvalidCredentials
            res.message = 'account locked'
        }
    })

    // nobody changes entries below ou=people
    people.modify((req, res) => {
        res.status = ResultCode.InsufficientAccessRights
        res.message = 'ou=people is read only'
    })
}
```

## Methods

| Method                                         | Returns                    | Description                                          |
|------------------------------------------------|----------------------------|------------------------------------------------------|
| [`dn( dn )`](#dn)                              | `LdapRouter`               | Limits the handlers to a DN and everything below it  |
| [`bind( handler, [opts] )`](#operations)       | `LdapRouter`               | Registers a handler for bind requests                |
| [`search( handler, [opts] )`](#operations)     | `LdapRouter`               | Registers a handler for search requests              |
| [`compare( handler, [opts] )`](#operations)    | `LdapRouter`               | Registers a handler for compare requests             |
| [`add( handler, [opts] )`](#operations)        | `LdapRouter`               | Registers a handler for add requests                 |
| [`modify( handler, [opts] )`](#operations)     | `LdapRouter`               | Registers a handler for modify requests              |
| [`delete( handler, [opts] )`](#operations)     | `LdapRouter`               | Registers a handler for delete requests              |
| [`modifyDn( handler, [opts] )`](#operations)   | `LdapRouter`               | Registers a handler for modify DN (rename, move) requests |

To scope the router to one API, use [`app.api( title ).ldap()`](/docs/javascript-api/mokapi/app/api.md).
The title must match `info.title` of the LDAP configuration.

``` box=warning
Mokapi reads `info.title` of an LDAP configuration only from YAML. In a JSON configuration the
title is ignored, so `api` is an empty string and `app.api('My API').ldap()` never matches.
Use a YAML configuration if you scope handlers by API.
```

## dn

Returns a router whose handlers only run for requests whose target DN is the given DN or lies
below it (the whole subtree).

| Parameter | Type   | Description                                                       |
|-----------|--------|-------------------------------------------------------------------|
| dn        | string | DN of the subtree, e.g. `ou=people,dc=example,dc=com`. `''` matches all DNs |

The target DN depends on the operation:

| Operation                                  | Target DN                |
|--------------------------------------------|--------------------------|
| bind                                       | The DN to bind as        |
| compare, add, modify, delete, modifyDn     | The DN of the entry      |
| search                                     | The base DN of the search |

For a search, only the base DN counts. The DNs of the entries in the result don't. A handler for
`ou=people,dc=example,dc=com` runs for a search with that base DN or a base DN below it, but not
for a search with base DN `dc=example,dc=com`, even if the result contains people.

Matching ignores upper and lower case and spaces around `,` and `=`. These handlers match the
same requests:

```javascript
app.ldap().dn('ou=people,dc=example,dc=com')
app.ldap().dn('OU = People , DC=Example,dc=COM')
```

Matching is by RDN: `ou=people,dc=example,dc=com` doesn't match the DN
`xou=people,dc=example,dc=com`.

Chaining `dn()` narrows the subtree. The new DN must lie within the current one. Otherwise the
returned router matches nothing, and the handlers registered on it never run. This includes a
wider DN and `dn('')` after a non-empty DN.

```javascript
import { app } from 'mokapi'

export default function() {
    const dc = app.ldap().dn('dc=example,dc=com')
    const people = dc.dn('ou=people,dc=example,dc=com') // narrower: ok
    const groups = people.dn('ou=groups,dc=example,dc=com') // not within ou=people: matches nothing
}
```

## Operations

`bind`, `search`, `compare`, `add`, `modify`, `delete` and `modifyDn` register a handler for
one operation. All handlers that match a request run in `priority` order.

| Parameter       | Type     | Description                                                                                            |
|-----------------|----------|--------------------------------------------------------------------------------------------------------|
| handler         | function | Function that receives the request and the response of the operation                                   |
| opts (optional) | object   | [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md) such as `priority`, `track`, `tags` |

A handler receives the request and the response: `(request, response) => {}`. The request is a
read-only copy. Writes to it are ignored. Every request has the field `api`, the `info.title` of
the LDAP API that received it.

### Read and write operations

Bind, search and compare are read operations. The directory computes its answer first, then the
handlers run and see it in `response`. Changing the response changes what the client gets.

Add, modify, delete and modifyDn are write operations. The handlers run before Mokapi applies
the change, and `response.status` starts as `Success`. If the status isn't `Success` after all
handlers ran, Mokapi doesn't apply the change and answers the client with the status and message
of the handler. If the status is still `Success`, Mokapi applies the change and answers as
usual, for example with `EntryAlreadyExists` for an entry that exists.

Handlers can't write to the directory. They can only inspect a write or reject it.

### Request and response

Bind, compare and the write operations share one response.

| Name    | Type   | Description                                                                         |
|---------|--------|-------------------------------------------------------------------------------------|
| status  | number | Result code, e.g. `ResultCode.InvalidCredentials` from [`mokapi/ldap`](/docs/javascript-api/mokapi-ldap/resultcode.md) |
| message | string | Diagnostic message for the client                                                   |

If a handler changes `status` but not `message`, the client gets the standard text of the new
status. A `message` set by the handler always wins. A `status` outside 0-255 is recorded as an
error of the handler and ignored.

**bind**

| Name     | Type   | Description                                                   |
|----------|--------|---------------------------------------------------------------|
| api      | string | Name of the LDAP API (`info.title`)                           |
| dn       | string | DN to bind as. Empty for an anonymous bind                    |
| password | string | Password of the simple bind                                   |

The response holds the answer of the directory, `Success` or `InvalidCredentials`.

Anonymous binds run the bind handlers with `dn: ''` and `password: ''`. SASL binds and binds
with an unsupported LDAP version run no handler.

**compare**

| Name      | Type   | Description                         |
|-----------|--------|-------------------------------------|
| api       | string | Name of the LDAP API (`info.title`) |
| dn        | string | DN of the entry to compare          |
| attribute | string | Attribute to compare                |
| value     | string | Value to compare with               |

The response holds `CompareTrue` or `CompareFalse`. A missing entry or attribute gives `CompareFalse`.

**add**

| Name       | Type                                  | Description                         |
|------------|---------------------------------------|-------------------------------------|
| api        | string                                | Name of the LDAP API (`info.title`) |
| dn         | string                                | DN of the new entry                 |
| attributes | `{ type: string, values: string[] }[]` | Attributes of the new entry         |

**modify**

| Name    | Type                                                                          | Description                         |
|---------|-------------------------------------------------------------------------------|-------------------------------------|
| api     | string                                                                        | Name of the LDAP API (`info.title`) |
| dn      | string                                                                        | DN of the entry to modify           |
| changes | `{ operation: 'add' \| 'delete' \| 'replace', attribute: string, values: string[] }[]` | The changes in request order        |

**delete**

| Name | Type   | Description                         |
|------|--------|-------------------------------------|
| api  | string | Name of the LDAP API (`info.title`) |
| dn   | string | DN of the entry to delete           |

**modifyDn**

| Name         | Type    | Description                                                       |
|--------------|---------|-------------------------------------------------------------------|
| api          | string  | Name of the LDAP API (`info.title`)                               |
| dn           | string  | DN of the entry to rename or move                                 |
| newRdn       | string  | New RDN of the entry                                              |
| deleteOldRdn | boolean | Whether the old RDN value is removed from the entry               |
| newSuperior  | string  | DN of the new parent. Empty if the entry stays below its parent   |

**search**

The request is the same as for [`on('ldap')`](/docs/javascript-api/mokapi/on.md#event-ldap). It
has `api` and the target is `baseDN`, not `dn`.

| Name              | Type     | Description                                                   |
|-------------------|----------|---------------------------------------------------------------|
| api               | string   | Name of the LDAP API (`info.title`)                           |
| baseDN            | string   | Base DN of the search                                         |
| scope             | number   | `0` base object, `1` single level, `2` whole subtree. See [SearchScope](/docs/javascript-api/mokapi-ldap/searchscope.md) |
| dereferencePolicy | number   | Alias dereference policy                                      |
| sizeLimit         | number   | Maximum number of entries to return                           |
| timeLimit         | number   | Maximum time in seconds                                       |
| typesOnly         | boolean  | Only retrieve attribute names, not their values               |
| filter            | string   | String representation of the search filter                    |
| attributes        | string[] | Attributes to return                                          |

The search response has `results`, `status` and `message`. `results` is a list of
`{ dn: string, attributes: { [name: string]: string[] } }`.

## Rejecting a change

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    const locked = app.api('Company LDAP').ldap().dn('ou=locked,dc=example,dc=com')

    const reject = (req, res) => {
        res.status = ResultCode.InsufficientAccessRights
        res.message = 'ou=locked is read only'
    }
    locked.add(reject)
    locked.modify(reject)
    locked.delete(reject)
    locked.modifyDn(reject)
}
```

An LDAP client that adds, changes, deletes or renames an entry below `ou=locked` gets
`insufficientAccessRights (50)` with the message. The entry stays as it is, and the dashboard
log shows the status of the handler. With `res.status = ResultCode.UnwillingToPerform` and no
message, the client gets the standard text for that code.

## Errors, priority and tracking

When a handler throws an error, the error is recorded as an error of the action in the dashboard
log and the remaining handlers still run. Changes the handler made to the response before the
error stay, so set `res.status` only once you're sure you want it.

`priority` orders the handlers of one request, higher values run first. With `track: true`, the
handler shows up as an action in the dashboard log, even if it changes nothing. See
[EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

```javascript
import { app } from 'mokapi'

export default function() {
    app.ldap().search((req, res) => {
        console.log(`[${req.api}] search ${req.baseDN} ${req.filter}`)
    }, { track: true, tags: { name: 'log-searches' } })
}
```

[`on('ldap')`](/docs/javascript-api/mokapi/on.md#event-ldap) handlers run for the same search
event, so both styles can be combined.
