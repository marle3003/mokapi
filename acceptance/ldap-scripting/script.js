// The LDAP scripting page (docs/ldap/scripting.md) shows this script.
import { app, delay } from 'mokapi'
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

    // 3 Error: every search below ou=reports fails
    app.ldap().dn('ou=reports,dc=example,dc=com').search((req, res) => {
        res.status = ResultCode.Busy
        res.message = 'try again later'
        res.results = []
    }, { tags: { name: 'reports-busy' } })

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

    // 5 Delay: a search below ou=groups answers after two seconds
    app.ldap().dn('ou=groups,dc=example,dc=com').search(async () => {
        await delay('2s')
    }, { tags: { name: 'slow-groups' } })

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
