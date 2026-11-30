import { app, on } from 'mokapi'
import { ResultCode, SearchScope } from 'mokapi/ldap'

// every request a handler has seen, read by the acceptance test
const received = []

function record(handler, operation, req) {
    received.push({
        handler,
        operation,
        api: req.api,
        // a search targets its base DN, every other operation the DN of its request
        dn: operation === 'search' ? req.baseDN : req.dn,
        password: req.password,
        scope: req.scope,
    })
}

const operations = ['bind', 'search', 'compare', 'add', 'modify', 'delete', 'modifyDn']

// registers a recording handler for every operation of a router
function recordAll(name, router) {
    for (const operation of operations) {
        router[operation]((req) => { record(name, operation, req) })
    }
}

export default function() {
    app.http().get('/received', (req, res) => {
        res.data = received
    })
    app.http().get('/constants', (req, res) => {
        res.data = { ResultCode, SearchScope }
    })

    const company = app.api('Company LDAP').ldap()
    recordAll('all', app.ldap())
    recordAll('company', company)
    recordAll('other', app.api('Other LDAP').ldap())
    recordAll('people', company.dn('ou=people,dc=example,dc=com'))
    recordAll('groups', company.dn('ou=groups,dc=example,dc=com'))
    // the same subtree written with other case and spaces around ',' and '='
    recordAll('people-spaced', app.ldap().dn('OU = People , DC=Example,dc=COM'))

    on('ldap', (req) => { record('on-ldap', 'search', req) })

    // the directory says yes, the script says no
    app.ldap().bind((req, res) => {
        if (req.dn === 'uid=locked,ou=people,dc=example,dc=com') {
            res.status = ResultCode.InvalidCredentials
            res.message = 'account locked'
        }
    })
    // the directory says no, the script says yes, whatever the password
    app.ldap().bind((req, res) => {
        if (req.dn === 'uid=guest,ou=people,dc=example,dc=com') {
            res.status = ResultCode.Success
        }
    })
    // anonymous binds are not allowed
    app.ldap().bind((req, res) => {
        if (req.dn === '') {
            res.status = ResultCode.UnwillingToPerform
        }
    })

    app.ldap().compare((req, res) => {
        if (req.dn === 'uid=bob,ou=people,dc=example,dc=com' && req.value === 'fake@example.com') {
            res.status = ResultCode.CompareTrue
        }
        if (req.dn === 'uid=alice,ou=people,dc=example,dc=com' && req.value === 'alice@example.com') {
            res.status = ResultCode.CompareFalse
        }
    })

    // writes below ou=locked are rejected, the entries stay as they are
    const locked = company.dn('ou=locked,dc=example,dc=com')
    const reject = (req, res) => {
        if (req.dn === 'uid=nomessage,ou=locked,dc=example,dc=com') {
            res.status = ResultCode.UnwillingToPerform
            return
        }
        res.status = ResultCode.InsufficientAccessRights
        res.message = 'ou=locked is read only'
    }
    locked.add(reject)
    locked.modify(reject)
    locked.delete(reject)
    locked.modifyDn(reject)

    // a handler that throws keeps the changes it made before, the other handlers still run
    const throwing = app.ldap().dn('ou=throwing,dc=example,dc=com')
    throwing.add((req, res) => {
        res.status = ResultCode.InsufficientAccessRights
        throw new Error('boom')
    }, { priority: 10 })
    throwing.add(() => {}, { tags: { order: 'second' }, track: true })

    // handlers that track every request, registered in the opposite order of their priority
    const tracked = company.dn('ou=tracked,dc=example,dc=com')
    for (const operation of operations) {
        tracked[operation](() => {}, { tags: { order: 'second' }, track: true })
        tracked[operation](() => {}, { tags: { order: 'first' }, priority: 10, track: true })
    }

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
