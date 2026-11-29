---
title: Scripting LDAP with Mokapi
description: Use Mokapi Scripts to reject or accept a login, change search results, return errors, make a subtree read-only, delay a response and lock an account after failed binds in your mocked LDAP directory.
---
# Scripting LDAP with Mokapi

A Mokapi Script controls how your mocked LDAP directory answers beyond what the LDIF files contain. It can
reject a login although the password is correct, change the entries of a search result, fail requests with a
result code, refuse changes below a subtree, delay a response and remember what a client did.

## Setup

The examples on this page share one LDAP configuration, one LDIF file and one script. The directory has a
normal user (`alice`), a locked account, a guest, a disabled user and the subtrees `ou=reports` and
`ou=archive`.

```yaml tab=ldap.yml
ldap: 1.0 # version of the file format, not the LDAP protocol version
info:
  title: Company Directory
host: :1389
server:
  namingContexts:
    - dc=example,dc=com
files:
  - ./users.ldif
```

```ldif tab=users.ldif
dn: dc=example,dc=com
objectClass: top

dn: ou=people,dc=example,dc=com
objectClass: organizationalUnit
ou: people

dn: ou=groups,dc=example,dc=com
objectClass: organizationalUnit
ou: groups

dn: ou=reports,dc=example,dc=com
objectClass: organizationalUnit
ou: reports

dn: ou=archive,dc=example,dc=com
objectClass: organizationalUnit
ou: archive

dn: uid=alice,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: alice
cn: Alice Smith
givenName: Alice
sn: Smith
userPassword: secret

dn: uid=bob,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: bob
cn: Bob Jones
givenName: Bob
sn: Jones
userPassword: secret

dn: uid=carol,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: carol
cn: Carol Miller
givenName: Carol
sn: Miller
userPassword: secret

dn: uid=locked,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: locked
cn: Locked Account
givenName: Locked
sn: Account
userPassword: secret

dn: uid=guest,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: guest
cn: Guest User
givenName: Guest
sn: User
userPassword: secret

dn: uid=dave,ou=people,dc=example,dc=com
objectClass: inetOrgPerson
uid: dave
cn: Dave Brown
givenName: Dave
sn: Brown
userPassword: secret
nsAccountLock: true

dn: cn=developers,ou=groups,dc=example,dc=com
objectClass: groupOfNames
cn: developers
member: uid=alice,ou=people,dc=example,dc=com
member: uid=bob,ou=people,dc=example,dc=com

dn: cn=admins,ou=groups,dc=example,dc=com
objectClass: groupOfNames
cn: admins
member: uid=alice,ou=people,dc=example,dc=com

dn: cn=quarterly,ou=reports,dc=example,dc=com
objectClass: device
cn: quarterly

dn: uid=old-user,ou=archive,dc=example,dc=com
objectClass: inetOrgPerson
uid: old-user
cn: Old User
givenName: Old
sn: User
mail: old-user@example.com
```

Each task shows its part of `script.js`. To run all examples, put the parts together: use a single
`import { app, delay } from 'mokapi'` and `import { ResultCode } from 'mokapi/ldap'` at the top and move the code
of every task into the one `export default function()` that the script exports. Keep the order of the page.
Handlers of a script run in the order they're registered, and each one sees the result of the previous one. The
bind handler of the last task relies on that. Start Mokapi with the configuration and the script:

```bash
mokapi ldap.yml script.js
```

Mokapi serves the directory on `localhost:1389`, so you don't need root rights. The commands use the OpenLDAP
client tools. `-x` selects simple authentication and `-LLL` prints plain LDIF without comments.

## Control the login

A bind handler runs after the directory has checked the password and sees the answer in `res.status`. The first
handler rejects the locked account with `ResultCode.InvalidCredentials` and a message, although the password is
correct. The second handler accepts the guest with any password: a wrong password makes the directory answer
`InvalidCredentials`, and the handler sets the status to `Success`.

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    // 1 Login: the directory accepts the password of a locked account, the script doesn't
    app.ldap().bind((req, res) => {
        if (req.dn === 'uid=locked,ou=people,dc=example,dc=com') {
            res.status = ResultCode.InvalidCredentials
            res.message = 'account locked'
        }
    }, { tags: { name: 'locked-account' } })

    // 1 Login: the guest gets in with any password
    app.ldap().bind((req, res) => {
        if (req.dn === 'uid=guest,ou=people,dc=example,dc=com') {
            res.status = ResultCode.Success
        }
    }, { tags: { name: 'guest' } })
}
```

Bind as the locked account with the correct password:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -D "uid=locked,ou=people,dc=example,dc=com" -w secret -b "uid=locked,ou=people,dc=example,dc=com" -s base uid
```

```
ldap_bind: Invalid credentials (49)
	additional info: account locked
```

The guest gets in with a password that doesn't match:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -D "uid=guest,ou=people,dc=example,dc=com" -w anything -b "uid=guest,ou=people,dc=example,dc=com" -s base uid
```

```
ldap_bind: Success (0)
	additional info: Success
dn: uid=guest,ou=people,dc=example,dc=com
uid: guest
```

The handler only changes the status. Mokapi then sends the standard text of the new status, `Success`, as the message.

## Change search results

A search handler can replace `res.results`. This one drops entries with `nsAccountLock: true` and adds a
`displayName` built from `givenName` and `sn` to the other entries. It doesn't use `dn()`, so it runs for every
search.

```javascript
import { app } from 'mokapi'

export default function() {
    // 2 Results: hide disabled users and add a displayName to the other entries
    app.ldap().search((req, res) => {
        res.results = res.results
            .filter(entry => entry.attributes.nsAccountLock?.[0] !== 'true')
            .map(entry => {
                const { givenName, sn } = entry.attributes
                if (!givenName || !sn) {
                    return entry
                }
                return {
                    dn: entry.dn,
                    attributes: { ...entry.attributes, displayName: [`${givenName[0]} ${sn[0]}`] }
                }
            })
    }, { tags: { name: 'user-search' } })
}
```

Search the users without an attribute list and print only the DNs. `uid=dave` is missing:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -b "ou=people,dc=example,dc=com" "(objectClass=inetOrgPerson)" | grep '^dn:'
```

```
dn: uid=alice,ou=people,dc=example,dc=com
dn: uid=bob,ou=people,dc=example,dc=com
dn: uid=carol,ou=people,dc=example,dc=com
dn: uid=locked,ou=people,dc=example,dc=com
dn: uid=guest,ou=people,dc=example,dc=com
```

Alice's entry has the new attribute:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -b "ou=people,dc=example,dc=com" "(uid=alice)"
```

```
dn: uid=alice,ou=people,dc=example,dc=com
userPassword:: c2VjcmV0
objectClass: inetOrgPerson
displayName: Alice Smith
uid: alice
cn: Alice Smith
givenName: Alice
memberOf: cn=developers,ou=groups,dc=example,dc=com
memberOf: cn=admins,ou=groups,dc=example,dc=com
sn: Smith
```

The order of the attributes can differ between requests.

Mokapi cuts each entry down to the attributes the client asked for before the handler runs. If you pass an
attribute list that leaves out `nsAccountLock`, `givenName` and `sn`, such as `uid displayName`, the handler
doesn't see them: `uid=dave` is returned and `displayName` is missing.

## Return an error

A handler can answer with any result code. Here every search below `ou=reports` fails with
`ResultCode.Busy` and an empty result list. A client can use this to test its retry logic.

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    // 3 Error: every search below ou=reports fails
    app.ldap().dn('ou=reports,dc=example,dc=com').search((req, res) => {
        res.status = ResultCode.Busy
        res.message = 'try again later'
        res.results = []
    }, { tags: { name: 'reports-busy' } })
}
```

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -b "ou=reports,dc=example,dc=com" "(objectClass=*)"
```

```
Server is busy (51)
Additional information: try again later
```

A search handler matches the base DN of the request only. A search with the base `dc=example,dc=com` and the
filter `(cn=quarterly)` still finds the entry in `ou=reports`.

## Make a subtree read-only

`dn()` limits handlers to a DN and everything below it. One handler registered for add, modify, delete and
modify DN refuses all four operations below `ou=archive` with `ResultCode.InsufficientAccessRights`. Mokapi
doesn't apply a refused change, so the entry stays as it is.

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    // 4 Read-only: nothing below ou=archive can be added, changed, deleted or renamed
    const archive = app.ldap().dn('ou=archive,dc=example,dc=com')
    const readOnly = (req, res) => {
        res.status = ResultCode.InsufficientAccessRights
        res.message = 'ou=archive is read only'
    }
    const readOnlyOptions = { tags: { name: 'archive-read-only' } }
    archive.add(readOnly, readOnlyOptions)
    archive.modify(readOnly, readOnlyOptions)
    archive.delete(readOnly, readOnlyOptions)
    archive.modifyDn(readOnly, readOnlyOptions)
}
```

Create `new-user.ldif` and `change-mail.ldif`:

```ldif tab=new-user.ldif
dn: uid=new-user,ou=archive,dc=example,dc=com
objectClass: inetOrgPerson
uid: new-user
cn: New User
sn: User
```

```ldif tab=change-mail.ldif
dn: uid=old-user,ou=archive,dc=example,dc=com
changetype: modify
replace: mail
mail: new-mail@example.com
```

Every write operation below `ou=archive` fails:

```bash
ldapadd -x -H ldap://localhost:1389 -f new-user.ldif
ldapmodify -x -H ldap://localhost:1389 -f change-mail.ldif
ldapdelete -x -H ldap://localhost:1389 "uid=old-user,ou=archive,dc=example,dc=com"
ldapmodrdn -x -H ldap://localhost:1389 -r "uid=old-user,ou=archive,dc=example,dc=com" "uid=former-user"
```

```
adding new entry "uid=new-user,ou=archive,dc=example,dc=com"
ldap_add: Insufficient access (50)
	additional info: ou=archive is read only
modifying entry "uid=old-user,ou=archive,dc=example,dc=com"
ldap_modify: Insufficient access (50)
	additional info: ou=archive is read only
ldap_delete: Insufficient access (50)
	additional info: ou=archive is read only
Rename Result: Insufficient access (50)
Additional info: ou=archive is read only
```

The old user is unchanged:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -b "ou=archive,dc=example,dc=com" "(objectClass=inetOrgPerson)" uid mail
```

```
dn: uid=old-user,ou=archive,dc=example,dc=com
mail: old-user@example.com
uid: old-user
```

Adding the same entry with the DN `uid=new-user,ou=people,dc=example,dc=com` works. A modify DN handler matches the
current DN of the entry, so moving an entry from `ou=people` into `ou=archive` isn't blocked.

## Delay a response

An `async` handler can wait with `await delay()`. Mokapi waits for the handler before it answers, and
serves other requests in the meantime. A search below `ou=groups` takes two seconds here, for example to test the
timeout of a client. As with `ou=reports`, only searches with this base DN or below are delayed.

```javascript
import { app, delay } from 'mokapi'

export default function() {
    // 5 Delay: a search below ou=groups answers after two seconds
    app.ldap().dn('ou=groups,dc=example,dc=com').search(async () => {
        await delay('2s')
    }, { tags: { name: 'slow-groups' } })
}
```

```bash
time ldapsearch -x -H ldap://localhost:1389 -LLL -b "ou=groups,dc=example,dc=com" "(objectClass=groupOfNames)" cn
```

```
dn: cn=developers,ou=groups,dc=example,dc=com
cn: developers

dn: cn=admins,ou=groups,dc=example,dc=com
cn: admins
```

`time` reports about 2 seconds of real time.

## Keep state

A variable declared inside `export default function()` lives as long as the script. This handler counts failed
binds per DN and locks the account after the third one in a row. From then on, every bind of that DN fails with
`InvalidCredentials` and the message `account locked`, even with the correct password. Task one locks an account
statically, this task dynamically.

The handler checks the lock first. Then it counts a failed bind or, after a successful one, resets the count. It
comes after the handlers of the first task, so it sees the status that they set.

```javascript
import { app } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

export default function() {
    // 6 State: lock an account after three failed binds in a row. This handler is
    // registered after the ones above, so it sees their result.
    const failedBinds = {}
    app.ldap().bind((req, res) => {
        const dn = req.dn.toLowerCase()
        if (failedBinds[dn] >= 3) {
            res.status = ResultCode.InvalidCredentials
            res.message = 'account locked'
        } else if (res.status === ResultCode.InvalidCredentials) {
            failedBinds[dn] = (failedBinds[dn] ?? 0) + 1
        } else if (res.status === ResultCode.Success) {
            delete failedBinds[dn]
        }
    }, { tags: { name: 'failed-binds' } })
}
```

Bind as bob with a wrong password three times:

```bash
for i in 1 2 3; do
  ldapsearch -x -H ldap://localhost:1389 -LLL -D "uid=bob,ou=people,dc=example,dc=com" -w wrong -b "uid=bob,ou=people,dc=example,dc=com" -s base uid
done
```

```
ldap_bind: Invalid credentials (49)
ldap_bind: Invalid credentials (49)
ldap_bind: Invalid credentials (49)
```

The fourth bind fails with the correct password:

```bash
ldapsearch -x -H ldap://localhost:1389 -LLL -D "uid=bob,ou=people,dc=example,dc=com" -w secret -b "uid=bob,ou=people,dc=example,dc=com" -s base uid
```

```
ldap_bind: Invalid credentials (49)
	additional info: account locked
```

Other users are unaffected, alice still binds. A successful bind resets the count of a DN, so only failures in a
row lock an account. The state is gone when Mokapi reloads the script or restarts.

## See it in the dashboard

Select a request in the request log and open the **Details** sub tab, see
[Request details](/docs/ldap/dashboard.md#request-details). The **Event Handlers** section lists the handlers that
ran for the request, and the status and message of the response show the answer of the handler. A handler appears
only if it changed something or wrote a log entry. For bob's locked bind, only the `failed-binds` handler is
listed, with the status `InvalidCredentials` and the message `account locked`. The handlers of the first task
changed nothing for this DN, so they aren't listed.

Each handler lists its tags. Mokapi sets some itself, and you add your own with the `tags` option, as the script
does with `name`. See [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md).

## Reference

- [LdapRouter](/docs/javascript-api/mokapi/app/ldap-router.md): `app.ldap()` with `dn()`, `bind()`, `search()`, `compare()`, `add()`, `modify()`, `delete()` and `modifyDn()`
- [ResultCode](/docs/javascript-api/mokapi-ldap/resultcode.md): the result codes from `mokapi/ldap`
- [delay](/docs/javascript-api/mokapi/delay.md): delay a handler without blocking others
- [EventArgs](/docs/javascript-api/mokapi/eventhandler/eventargs.md): `priority`, `track` and `tags` of a handler
- [`on('ldap')`](/docs/javascript-api/mokapi/on.md): the event handler API for search requests
