import { app, on } from 'mokapi'
import { ResultCode } from 'mokapi/ldap'

// every request a handler has seen, read by the acceptance test
const received = []

function record(handler, operation, req) {
    received.push({
        handler,
        operation,
        api: req.api,
        // a search targets its base DN, every other operation the DN of its request
        dn: operation === 'search' ? req.baseDN : req.dn,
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

    const company = app.api('Company LDAP').ldap()
    recordAll('all', app.ldap())
    recordAll('company', company)
    recordAll('other', app.api('Other LDAP').ldap())

    on('ldap', (req) => { record('on-ldap', 'search', req) })

    // adding below ou=locked is rejected, the entry is not created
    company.dn('ou=locked,dc=example,dc=com').add((req, res) => {
        res.status = ResultCode.InsufficientAccessRights
        res.message = 'ou=locked is read only'
    })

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
