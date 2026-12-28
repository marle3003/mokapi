import { app } from 'mokapi'
import { describeConfig } from './helpers'
import { serviceFiles } from './service-files'

export default function () {
    app.http()
        .operation('serviceLdap', (req, res) => {
            const server = servers.find(x => x.name === req.path['name']) ?? servers[0]
            res.data = { ...server, configs: [describeConfig(serviceFiles.ldap)] }
        })
        .operation('ldapEntry', (req, res) => {
            // req.query has null for a missing and for an empty parameter, but an empty dn is the root entry
            if (!req.url.query.split('&').some(part => part.split('=')[0] === 'dn')) {
                res.statusCode = 400
                res.data = { message: "missing query parameter 'dn'" }
                return
            }
            const entry = findLdapEntry(req.path['name'], req.query['dn'] ?? '')
            if (!entry) {
                res.rebuild(404)
                return
            }
            res.data = entry
        })
}

export interface LdapEntry {
    dn: string
    attributes: Record<string, string[]>
}

// The entries of the directories, as the search lists them and /api/services/ldap/{name}/entry answers them.
export const entries: Record<string, LdapEntry[]> = {
    'LDAP Testserver': [
        { dn: '', attributes: { objectClass: ['top'], namingContexts: ['dc=mokapi,dc=io'] } },
        { dn: 'dc=mokapi,dc=io', attributes: { objectClass: ['top', 'domain'], dc: ['mokapi'] } },
        { dn: 'cn=users,dc=mokapi,dc=io', attributes: { objectClass: ['top', 'organizationalUnit'], cn: ['users'] } },
        {
            dn: 'cn=alice,cn=users,dc=mokapi,dc=io',
            attributes: {
                objectClass: ['top', 'person', 'inetOrgPerson'],
                cn: ['alice'],
                sn: ['Liddell'],
                mail: ['alice@mokapi.io'],
                userPassword: ['s3cret']
            }
        },
        {
            dn: 'cn=bob,cn=users,dc=mokapi,dc=io',
            attributes: {
                objectClass: ['top', 'person', 'inetOrgPerson'],
                cn: ['bob'],
                sn: ['Builder'],
                mail: ['bob@mokapi.io', 'bob.builder@mokapi.io'],
                'UserPassword;x-hash': ['4a7d1ed4', '9c2f6b1e']
            }
        }
    ],
    'LDAP Second Server': [
        { dn: 'dc=second,dc=io', attributes: { objectClass: ['top', 'domain'], dc: ['second'] } },
        { dn: 'cn=carol,dc=second,dc=io', attributes: { objectClass: ['top', 'person'], cn: ['carol'], sn: ['Singer'] } }
    ]
}

// Mokapi is a development tool without a login: the dashboard shows an entry, but not the secrets of the directory.
const maskedPassword = '********'

// userPassword in any case and with options (userPassword;x-foo), like IsPasswordAttribute in providers/directory/entry.go
export function isPasswordAttribute(name: string): boolean {
    return name.split(';')[0]!.toLowerCase() === 'userpassword'
}

// The DN is compared like the directory does: case and spaces around the parts don't matter.
const normalizedDn = (dn: string) => dn.split(',').map(part => part.split('=').map(x => x.trim()).join('=')).join(',').toLowerCase()

// The entry with the password masked, undefined for an unknown service or DN.
export function findLdapEntry(service: string, dn: string): LdapEntry | undefined {
    const entry = (entries[service] ?? []).find(x => normalizedDn(x.dn) === normalizedDn(dn))
    if (!entry) {
        return undefined
    }
    const attributes: Record<string, string[]> = {}
    for (const [name, values] of Object.entries(entry.attributes)) {
        attributes[name] = isPasswordAttribute(name) ? values.map(() => maskedPassword) : values
    }
    return { dn: entry.dn, attributes }
}

export const servers = [
    {
        name: "LDAP Testserver",
        description: "This is a sample LDAP server",
        version: "1.0",
        server: "0.0.0.0:389",
    },
    {
        name: "LDAP Second Server",
        description: "Another sample LDAP server",
        version: "1.0",
        server: "0.0.0.0:636",
    }
]

export const searches = [
    {
        id: "a1289b9b-aff7-4c53-92a0-808c7ce7d907",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "search"
        },
        time:  '2025-02-27T11:52:25.482366+01:00',
        data: {
            duration: 30,
            request: {
                operation: 'Search',
                baseDN: 'dc=mokapi,dc=io',
                scope: 'SingleLevel',
                sizeLimit: 10,
                timeLimit: 30,
                filter: '(objectClass=user)',
                attributes: [
                    'memberOf', 'thumbnailphoto'
                ]
            },
            response: {
                status: 'Success',
                results: [
                    {
                        dn: 'cn=turangal,cn=users,dc=mokapi,dc=io',
                        attributes: {}
                    },
                    {
                        dn: 'cn=farnsworthh,cn=users,dc=mokapi,dc=io',
                        attributes: {}
                    },
                    {
                        dn: 'cn=fryp,cn=users,dc=mokapi,dc=io',
                        attributes: {}
                    },
                    {
                        dn: 'cn=wonga,cn=users,dc=mokapi,dc=io',
                        attributes: {}
                    },
                ]
            }
        }
    },
    {
        id: "fbe9ade9-2adc-451b-a86b-a900c06c0058",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "modify"
        },
        time:  '2025-02-27T11:50:50.482366+01:00',
        data: {
            duration: 5,
            request: {
                operation: 'Modify',
                dn: 'cn=turangal,cn=users,dc=mokapi,dc=io',
                items: [
                    {
                        modification: 'Add',
                        attribute: {
                            type: 'foo',
                            values: ['bar']
                        }
                    }
                ]
            },
            response: {
                status: 'Success',
            }
        }
    },
    {
        id: "762b4a9e-7f26-4314-8ffd-7ae1922ab330",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "add"
        },
        time:  '2025-02-27T11:50:25.482366+01:00',
        data: {
            duration: 1,
            request: {
                operation: 'Add',
                dn: 'cn=alice,cn=users,dc=mokapi,dc=io',
                attributes: [
                    {
                        type: 'sn',
                        values: [ 'Smith' ]
                    },
                    {
                        type: 'objectClass',
                        values: [ 'top', 'person' ]
                    },
                    {
                        type: 'cn',
                        values: [ 'alice' ]
                    }
                ]
            },
            response: {
                status: 'Success',
            }
        }
    },
    {
        id: "23636b50-e19b-4acc-afc0-f5918a7d2e64",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "delete"
        },
        time:  '2025-02-27T11:50:10.482366+01:00',
        data: {
            duration: 1,
            request: {
                operation: 'Delete',
                dn: 'cn=turangal,cn=users,dc=mokapi,dc=io',
            },
            response: {
                status: 'NoSuchObject',
                matchedDn: 'cn=users,dc=mokapi,dc=io',
                message: 'delete operation failed: the specified entry does not exist: cn=turangal,cn=users,dc=mokapi,dc=io'
            }
        }
    },
    {
        id: "2fa8df80-9b15-427b-9c6d-0503aec06ed3",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "modifydn"
        },
        time:  '2025-02-27T11:49:25.482366+01:00',
        data: {
            duration: 1,
            request: {
                operation: 'ModifyDN',
                dn: 'cn=turangal,cn=users,dc=mokapi,dc=io',
                newRdn: 'cn=foo',
                deleteOldDn: false,
                newSuperiorDn: 'cn=bar,dc=mokapi,dc=io'
            },
            response: {
                status: 'Success',
            }
        }
    },
    {
        id: "34cbe69d-948c-43e3-aa19-df83c09116c4",
        traits: {
            namespace: "ldap",
            name: "LDAP Testserver",
            operation: "compare"
        },
        time:  '2025-02-27T11:49:10.482366+01:00',
        data: {
            duration: 1,
            request: {
                operation: 'Compare',
                dn: 'cn=turangal,cn=users,dc=mokapi,dc=io',
                attribute: 'foo',
                value: 'bar'
            },
            response: {
                status: 'CompareTrue',
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000001",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "bind" },
        time: '2025-02-27T11:48:50.482366+01:00',
        data: {
            duration: 2,
            request: {
                operation: 'Bind',
                version: '3',
                name: 'cn=admin,dc=mokapi,dc=io',
                password: 'secret',
                auth: 'simple'
            },
            response: {
                status: 'Success',
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000002",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "unbind" },
        time: '2025-02-27T11:48:40.482366+01:00',
        data: {
            duration: 0,
            request: {
                operation: 'Unbind',
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000003",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "search" },
        time: '2025-02-27T11:48:30.482366+01:00',
        data: {
            duration: 12,
            request: {
                operation: 'Search',
                baseDN: 'dc=mokapi,dc=io',
                scope: 'WholeSubtree',
                sizeLimit: 0,
                timeLimit: 0,
                filter: '(cn=alice)',
                attributes: [ 'cn', 'sn', 'objectClass' ]
            },
            response: {
                status: 'Success',
                results: [
                    {
                        dn: 'cn=alice,cn=users,dc=mokapi,dc=io',
                        attributes: {
                            cn: [ 'alice' ],
                            sn: [ 'Smith' ],
                            objectClass: [ 'top', 'person' ]
                        }
                    },
                    {
                        dn: 'cn=alice2,cn=users,dc=mokapi,dc=io',
                        attributes: {
                            cn: [ 'alice2' ],
                            sn: [ 'Jones' ],
                            objectClass: [ 'top', 'person' ]
                        }
                    }
                ]
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000004",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "search" },
        time: '2025-02-27T11:48:20.482366+01:00',
        data: {
            duration: 8,
            request: {
                operation: 'Search',
                baseDN: 'dc=mokapi,dc=io',
                scope: 'BaseObject',
                sizeLimit: 1,
                timeLimit: 10,
                filter: '(objectClass=*)',
                attributes: []
            },
            response: {
                status: 'Success',
                results: [
                    {
                        dn: 'dc=mokapi,dc=io',
                        attributes: {}
                    }
                ]
            },
            actions: [
                {
                    duration: 1500000,
                    tags: {
                        name: "dashboard",
                        file: "examples/mokapi/ldap_handler.js",
                        fileKey: "c7d6b1a2-5f0e-4c4a-9d0a-1b3c8e7f2a10",
                        event: "ldap"
                    },
                    logs: [
                        { level: 'info', message: 'a custom log message from the ldap handler' }
                    ],
                    parameters: [
                        JSON.stringify({
                            operation: 'Search',
                            baseDN: 'dc=mokapi,dc=io',
                            scope: 'BaseObject',
                            filter: '(objectClass=*)'
                        }),
                        JSON.stringify({
                            status: 'Success',
                            results: [ { dn: 'dc=mokapi,dc=io', attributes: {} } ]
                        })
                    ]
                }
            ]
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000005",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "add" },
        time: '2025-02-27T11:48:10.482366+01:00',
        failure: { status: 'EntryAlreadyExists', reason: 'add operation failed: entry already exists: cn=bob,cn=users,dc=mokapi,dc=io' },
        data: {
            duration: 1,
            request: {
                operation: 'Add',
                dn: 'cn=bob,cn=users,dc=mokapi,dc=io',
                attributes: [
                    {
                        type: 'cn',
                        values: [ 'bob' ]
                    }
                ]
            },
            response: {
                status: 'EntryAlreadyExists',
                message: 'add operation failed: entry already exists: cn=bob,cn=users,dc=mokapi,dc=io',
                matchedDn: 'cn=users,dc=mokapi,dc=io'
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000006",
        traits: { namespace: "ldap", name: "LDAP Testserver", operation: "search" },
        time: '2025-02-27T11:48:00.482366+01:00',
        data: {
            duration: 3,
            request: {
                operation: 'Search',
                baseDN: 'cn=users,dc=mokapi,dc=io',
                scope: 'SingleLevel',
                sizeLimit: 10,
                timeLimit: 30,
                filter: '(objectClass=group)',
                attributes: []
            },
            response: {
                status: 'Success',
                results: []
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000007",
        traits: { namespace: "ldap", name: "LDAP Second Server", operation: "bind" },
        time: '2025-02-27T11:47:50.482366+01:00',
        data: {
            duration: 2,
            request: {
                operation: 'Bind',
                version: '3',
                name: 'cn=reader,dc=example,dc=com',
                password: 'reader',
                auth: 'simple'
            },
            response: {
                status: 'Success',
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000008",
        traits: { namespace: "ldap", name: "LDAP Second Server", operation: "search" },
        time: '2025-02-27T11:47:40.482366+01:00',
        data: {
            duration: 4,
            request: {
                operation: 'Search',
                baseDN: 'dc=example,dc=com',
                scope: 'WholeSubtree',
                sizeLimit: 10,
                timeLimit: 30,
                filter: '(uid=reader)',
                attributes: []
            },
            response: {
                status: 'Success',
                results: [
                    {
                        dn: 'uid=reader,dc=example,dc=com',
                        attributes: {}
                    }
                ]
            }
        }
    },
    {
        id: "b1c1a001-0000-4000-8000-000000000009",
        traits: { namespace: "ldap", name: "LDAP Second Server", operation: "unbind" },
        time: '2025-02-27T11:47:30.482366+01:00',
        data: {
            duration: 0,
            request: {
                operation: 'Unbind',
            }
        }
    }
]
