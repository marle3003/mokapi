import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { SearchOutcome, SearchResponse, SearchResultItem } from '../../e2e/mocks/search'
import type { MockEvent } from '../../e2e/mocks/dashboard-data'

// The mock of GET /api/search/query (e2e/mocks/search.ts) has to behave like api/handler_search.go,
// because the Playwright tests and the component tests of the search only see this answer.

type Search = (query: Record<string, string | number | null>) => SearchOutcome

let search: Search
let ldap: typeof import('../../e2e/mocks/ldap')
let data: typeof import('../../e2e/mocks/dashboard-data')
let logs: typeof import('../../e2e/mocks/logs')

beforeAll(async () => {
  // mail.ts calls `open` when it is evaluated
  vi.stubGlobal('open', () => 'icon')
  search = (await import('../../e2e/mocks/search')).search
  ldap = await import('../../e2e/mocks/ldap')
  data = await import('../../e2e/mocks/dashboard-data')
  logs = await import('../../e2e/mocks/logs')
})

function found(query: Record<string, string | number | null>): SearchResponse {
  const outcome = search(query)
  expect(outcome.status).toBe(200)
  return outcome.body as SearchResponse
}

function failed(query: Record<string, string | number | null>) {
  const outcome = search(query)
  return { status: outcome.status, message: (outcome.body as { message: string }).message }
}

// every result of a group, page by page like the dashboard loads them
function allResults(query: Record<string, string | number | null>): SearchResultItem[] {
  const results: SearchResultItem[] = []
  for (let index = 0; ; index++) {
    const page = found({ ...query, limit: 20, index }).results ?? []
    results.push(...page)
    if (page.length < 20) {
      return results
    }
  }
}

const eventOf = (item: SearchResultItem) => item.event as MockEvent
const kindOf = (e: MockEvent) => `${e.traits.namespace ?? ''}:${e.traits.type ?? e.traits.operation ?? ''}`

describe('search mock: a recorded result', () => {
  it('has the shape of the index, the event of /api/events and the matched text', () => {
    const [failedRequest] = found({ q: 'findByStatus', group: 'recorded' }).results!.filter(x => eventOf(x).failure)

    expect(failedRequest).toMatchObject({
      type: 'Event',
      title: 'http://127.0.0.1:18080/pet/findByStatus',
      fragments: ['/pet/<mark>findByStatus</mark>', 'http://127.0.0.1:18080/pet/<mark>findByStatus</mark>'],
      params: {
        type: 'event',
        'traits.namespace': 'http',
        'traits.name': 'Swagger Petstore',
        'traits.path': '/pet/findByStatus',
        id: eventOf(failedRequest!).id,
      },
    })
    expect(eventOf(failedRequest!).failure).toEqual({ status: 'Script error', reason: 'An example script error message' })
  })

  it('carries exactly the event that /api/events lists', () => {
    const results = allResults({ q: '', group: 'recorded' })

    for (const result of results) {
      expect(result.event).toBe([...data.events, ...logs.logEntries].find(e => e.id === result.params.id))
    }
  })

  it('has the time in UTC without fractions of a second', () => {
    const [first] = found({ q: 'quarterly', group: 'recorded' }).results!

    expect(first!.time).toBe('2023-02-20T08:00:00Z')
  })

  it('is listed newest first', () => {
    const times = allResults({ q: '', group: 'recorded' }).map(x => Date.parse(x.event!.time))

    expect(times.length).toBeGreaterThan(20)
    expect(times).toEqual(times.slice().sort((a, b) => b - a))
  })

  it('does not list the messages of a stream', () => {
    const kinds = allResults({ q: '', group: 'recorded' }).map(x => x.event!.traits.type)

    expect(kinds).not.toContain('stream-message')
  })

  it('exists for every kind of event, failed ones included', () => {
    const events = allResults({ q: '', group: 'recorded' }).map(eventOf)

    expect(new Set(events.map(kindOf))).toEqual(new Set([
      'http:request', 'kafka:message', 'kafka:request', 'mqtt:message', 'mqtt:request', 'websocket:message',
      'websocket:connection', 'ldap:search', 'ldap:bind', 'ldap:add', 'ldap:modify', 'ldap:delete', 'ldap:modifydn',
      'ldap:compare', 'ldap:unbind', 'mail:', 'job:', 'http:log', ':log',
    ]))
    expect(events.filter(e => e.failure).map(e => e.traits.namespace)).toEqual(
      expect.arrayContaining(['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail', 'job']))
  })

  it.each([
    ['an HTTP request', 'http:request', 'http://127.0.0.1:18080/pet'],
    ['a Kafka message', 'kafka:message', 'GGOEWXXX0827'],
    ['a Kafka request', 'kafka:request', 'JoinGroup foo'],
    ['an MQTT message', 'mqtt:message', 'home/livingroom/temperature'],
    ['an MQTT request', 'mqtt:request', 'Connect'],
    ['a WebSocket message', 'websocket:message', '/chat'],
    ['a WebSocket connection', 'websocket:connection', 'Connect to /chats/general'],
    ['an LDAP search', 'ldap:search', '(objectClass=user)'],
    ['a mail', 'mail:', 'A test mail'],
    ['a mail without a subject', 'mail:', ''],
    ['a job run', 'job:', 'cron'],
    ['a failed job run', 'job:', 'Error in: cron'],
    ['a log entry', 'http:log', 'error: script examples/mokapi/pets.js failed: Referenc...'],
  ])('has the title of %s', (_, kind, title) => {
    const titles = allResults({ q: '', group: 'recorded' }).filter(x => kindOf(eventOf(x)) === kind).map(x => x.title)

    expect(titles).toContain(title)
  })

  it('has the domain of the service, a job run the one of the jobs', () => {
    const results = allResults({ q: '', group: 'recorded' })

    expect(results.find(x => x.title === 'A test mail')!.domain).toBe('Mail Testserver')
    expect(results.find(x => x.title === 'cron')!.domain).toBe('Job Execution')
    expect(results.find(x => kindOf(eventOf(x)) === ':log')!.domain).toBeUndefined()
  })

  it('has the id of the mail as a parameter, because the page of a mail is addressed by it', () => {
    const [mail] = found({ q: 'quarterly', group: 'recorded' }).results!

    expect(mail!.params.messageId).toBe('20230220-090000.001-2001@mokapi.io')
  })
})

describe('search mock: a defined result', () => {
  it('is one result per operation, without a status', () => {
    const results = allResults({ q: 'findByStatus', group: 'defined' })

    const operations = results.filter(x => x.params.method)
    expect(operations).toHaveLength(1)
    expect(operations[0]).toMatchObject({
      type: 'HTTP',
      domain: 'Swagger Petstore',
      title: '/pet/findByStatus',
      params: { type: 'http', service: 'Swagger Petstore', path: '/pet/findByStatus', method: 'GET' },
    })
    expect(operations[0]!.params).not.toHaveProperty('statusCode')
  })

  it('keeps the path besides its operations', () => {
    const results = allResults({ q: 'findByStatus', group: 'defined' })

    expect(results.find(x => !x.params.method)).toMatchObject({
      type: 'HTTP',
      title: '/pet/findByStatus',
      params: { type: 'http', service: 'Swagger Petstore', path: '/pet/findByStatus', methods: 'get' },
    })
  })

  it('exists for every kind of definition', () => {
    const results = allResults({ q: '', group: 'defined' })
    const kinds = new Set(results.map(x => {
      const p = x.params
      const detail = ['path', 'topic', 'channel', 'mailbox', 'entry'].find(k => k in p)
      return `${p.type}:${detail ?? 'service'}${p.method ? ':operation' : ''}`
    }))

    expect(kinds).toEqual(new Set([
      'http:service', 'http:path', 'http:path:operation', 'kafka:service', 'kafka:topic', 'mqtt:service', 'mqtt:topic',
      'websocket:service', 'websocket:channel', 'mail:service', 'mail:mailbox', 'ldap:service', 'ldap:entry',
    ]))
  })

  it('names a topic, a channel and a service like the index', () => {
    const titles = allResults({ q: '', group: 'defined' }).map(x => x.title)

    expect(titles).toEqual(expect.arrayContaining(['Kafka World', 'Topic mokapi.shop.products', 'Channel /chat', 'bob@mokapi.io']))
  })

  it('counts the entries of an LDAP service, the topics of a Kafka service', () => {
    const results = allResults({ q: '', group: 'defined' })

    expect(results.find(x => x.title === 'LDAP Testserver')!.params).toEqual(
      { type: 'ldap', service: 'LDAP Testserver', entries: String(ldap.entries['LDAP Testserver']!.length) })
    expect(results.find(x => x.title === 'Kafka World')!.params).toEqual({ type: 'kafka', service: 'Kafka World', topics: '5' })
  })

  it('names the entry of an LDAP result by its DN, the root entry by its title', () => {
    const entries = allResults({ q: '', group: 'defined' }).filter(x => x.params.type === 'ldap' && 'entry' in x.params)

    expect(entries.find(x => x.title === 'cn=alice,cn=users,dc=mokapi,dc=io')!.params).toEqual(
      { type: 'ldap', service: 'LDAP Testserver', entry: 'cn=alice,cn=users,dc=mokapi,dc=io' })
    expect(entries.find(x => x.title === 'Root entry')!.params.entry).toBe('')
  })

  it('does not find the password of an entry', () => {
    const results = found({ q: 's3cret', group: 'defined' })

    expect(results.results).toBeNull()
  })
})

describe('search mock: a file', () => {
  it('has the provider as its domain and the kind of file as its source', () => {
    const files = allResults({ q: '', group: 'files' })

    expect(files.find(x => x.title === 'file://foo.json')).toMatchObject({
      type: 'Config',
      domain: 'FILE',
      params: { type: 'config', id: 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8', source: 'OpenAPI' },
    })
    expect(new Set(files.map(x => x.params.source))).toEqual(new Set(['OpenAPI', 'AsyncAPI', 'Mail', 'LDAP', 'JavaScript']))
  })

  it('has the id of a file that /api/configs/{id} knows', () => {
    const known = [...data.configs, ...data.unlistedConfigs].map(x => x.id)

    for (const file of allResults({ q: '', group: 'files' })) {
      expect(known).toContain(file.params.id)
    }
  })
})

describe('search mock: the numbers', () => {
  it('count the results of a group, whatever the group of the request is', () => {
    const { facets } = found({ q: 'pet', group: 'defined' })

    expect(facets.group!.map(x => x.value)).toEqual(['recorded', 'defined', 'files'])
    for (const { value, count } of facets.group!) {
      expect(count, value).toBe(found({ q: 'pet', group: value }).total)
    }
  })

  it('have enough results for paging and for "Show all" in every group', () => {
    const totals = Object.fromEntries(found({ q: '', group: 'recorded' }).facets.group!.map(x => [x.value, x.count]))

    expect(totals.recorded).toBeGreaterThan(20)
    expect(totals.defined).toBeGreaterThan(20)
    expect(totals.files).toBeGreaterThan(6)
  })

  it('of the group follow the protocol, files belong to none', () => {
    const { facets } = found({ q: '', group: 'recorded', protocol: 'kafka' })

    expect(facets.group!.find(x => x.value === 'files')!.count).toBe(0)
    for (const { value, count } of facets.group!) {
      expect(count, value).toBe(found({ q: '', group: value, protocol: 'kafka' }).total)
    }
  })

  it('of the protocol list the protocols with results in a fixed order, and ignore the protocol', () => {
    const all = found({ q: '', group: 'recorded' }).facets.protocol!
    const kafka = found({ q: '', group: 'recorded', protocol: 'kafka' }).facets.protocol!

    expect(all.map(x => x.value)).toEqual(['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail'])
    expect(kafka).toEqual(all)
  })

  it('of the protocol leave out a protocol without a result and follow the query', () => {
    const { facets } = found({ q: 'alice', group: 'recorded' })

    expect(facets.protocol!.map(x => x.value)).toEqual(['websocket', 'ldap', 'mail'])
    expect(facets.protocol!.every(x => x.count > 0)).toBe(true)
  })

  it('of the protocol count the definitions and the events of a protocol', () => {
    const count = (protocol: string) => found({ q: '', group: 'defined', protocol }).total + found({ q: '', group: 'recorded', protocol }).total
    const { protocol } = found({ q: '', group: 'recorded' }).facets

    for (const { value, count: n } of protocol!) {
      expect(n, value).toBe(count(value))
    }
  })

  it('have no facet type, like the API', () => {
    expect(Object.keys(found({ q: '', group: 'recorded' }).facets)).toEqual(['group', 'protocol'])
  })
})

describe('search mock: the request', () => {
  it('filters by protocol, for definitions and for events', () => {
    const recorded = allResults({ q: '', group: 'recorded', protocol: 'mqtt' })
    const defined = allResults({ q: '', group: 'defined', protocol: 'mqtt' })

    expect(recorded.length).toBeGreaterThan(0)
    expect(recorded.every(x => eventOf(x).traits.namespace === 'mqtt')).toBe(true)
    expect(defined.length).toBeGreaterThan(0)
    expect(defined.every(x => x.params.type === 'mqtt')).toBe(true)
  })

  it('finds nothing for a protocol that does not exist, files without a protocol vanish', () => {
    expect(found({ q: '', group: 'recorded', protocol: 'foo' }).total).toBe(0)
    expect(found({ q: '', group: 'files', protocol: 'http' }).total).toBe(0)
  })

  it('is answered with null and the numbers if nothing is found', () => {
    const answer = found({ q: 'nothing-like-this', group: 'recorded' })

    expect(answer.results).toBeNull()
    expect(answer.total).toBe(0)
    expect(answer.facets.group).toEqual([
      { value: 'recorded', count: 0 }, { value: 'defined', count: 0 }, { value: 'files', count: 0 }])
  })

  it('pages with limit and index, ten results without a limit', () => {
    const first = found({ q: '', group: 'recorded' })
    const second = found({ q: '', group: 'recorded', limit: 6, index: 1 })

    expect(first.results).toHaveLength(10)
    expect(second.results).toHaveLength(6)
    expect(second.results!.map(x => x.params.id)).toEqual(first.results!.slice(6, 10).concat(
      found({ q: '', group: 'recorded', limit: 12 }).results!.slice(10, 12)).map(x => x.params.id))
    expect(second.total).toBe(first.total)
  })

  it('uses the defaults for a parameter that Mokapi gives as null because it is not in the URL', () => {
    const answer = found({ q: '', group: 'recorded', protocol: null, limit: null, index: null })

    expect(answer.results).toHaveLength(10)
    expect(answer.total).toBeGreaterThan(10)
  })

  it('ignores the old parameter type, like the API', () => {
    const results = allResults({ q: '', group: 'defined', type: 'Kafka' })

    expect(results.some(x => x.type !== 'Kafka')).toBe(true)
  })
})

describe('search mock: the query text', () => {
  const titles = (q: string) => (found({ q, group: 'recorded' }).results ?? []).map(x => x.title)

  it('matches whole words, without the case', () => {
    expect(titles('QUARTERLY')).toEqual(['Quarterly report'])
    expect(titles('quarter')).toEqual([])
  })

  it('matches the start of a word with *', () => {
    expect(titles('quarter*')).toEqual(['Quarterly report'])
  })

  it('finds a result with any of several words, with + all of them and without a word with -', () => {
    expect(titles('quarterly plain')).toEqual(expect.arrayContaining(['Quarterly report', 'A plain text mail']))
    expect(titles('+quarterly +plain')).toEqual([])
    expect(titles('mail -plain -test')).not.toContain('A plain text mail')
  })

  it('finds a phrase', () => {
    expect(titles('"quarterly report"')).toEqual(['Quarterly report'])
    expect(titles('"report quarterly"')).toEqual([])
  })

  it('finds the whole text of a log entry, although its title is cut', () => {
    const { results } = found({ q: 'ReferenceError', group: 'recorded' })

    expect(results!.map(x => x.title)).toEqual(['error: script examples/mokapi/pets.js failed: Referenc...'])
    expect(results![0]!.fragments).toEqual(['script examples/mokapi/pets.js failed: <mark>ReferenceError</mark>: foo is not defined'])
  })

  it('finds an event by its URL and the payload of a message', () => {
    expect(titles('127.0.0.1:18083/chat/cut')).toEqual(['http://127.0.0.1:18083/chat/cut'])
  })

  it('shows no matched text for a filter such as the namespace', () => {
    // a job run has nothing else with the word job
    const { results } = found({ q: 'job', group: 'recorded' })

    expect(results!.length).toBeGreaterThan(0)
    expect(results!.every(x => x.params['traits.namespace'] === 'job' && x.fragments === undefined)).toBe(true)
  })
})

describe('search mock: errors', () => {
  it('is a 400 for a query that can not be read', () => {
    expect(failed({ q: '"open quote', group: 'recorded' })).toEqual(
      { status: 400, message: "the query can't be read: parse error: unterminated quote" })
    expect(failed({ q: 'name:', group: 'recorded' })).toEqual({ status: 400, message: "the query can't be read: syntax error" })
  })

  it('is a 400 for an unknown group', () => {
    expect(failed({ q: 'pet', group: 'foo' })).toEqual({ status: 400, message: 'unknown group "foo"' })
  })

  it('is a 500 for anything else', () => {
    expect(failed({ q: 'crash', group: 'recorded' })).toEqual({ status: 500, message: 'index closed' })
  })
})

describe('search mock: an LDAP entry', () => {
  const dn = 'cn=alice,cn=users,dc=mokapi,dc=io'

  it('masks the password, in any case and with options', () => {
    const alice = ldap.findLdapEntry('LDAP Testserver', dn)!
    const bob = ldap.findLdapEntry('LDAP Testserver', 'cn=bob,cn=users,dc=mokapi,dc=io')!

    expect(alice.attributes.userPassword).toEqual(['********'])
    expect(alice.attributes.cn).toEqual(['alice'])
    expect(bob.attributes['UserPassword;x-hash']).toEqual(['********', '********'])
  })

  it('does not change the directory', () => {
    ldap.findLdapEntry('LDAP Testserver', dn)

    expect(ldap.entries['LDAP Testserver']!.find(x => x.dn === dn)!.attributes.userPassword).toEqual(['s3cret'])
  })

  it('is found by a DN in another case and with spaces', () => {
    expect(ldap.findLdapEntry('LDAP Testserver', 'CN=Alice, CN=Users ,dc=mokapi,dc=io')!.dn).toBe(dn)
  })

  it('is the root entry for an empty DN', () => {
    expect(ldap.findLdapEntry('LDAP Testserver', '')!.dn).toBe('')
  })

  it('is missing for an unknown DN or service', () => {
    expect(ldap.findLdapEntry('LDAP Testserver', 'cn=nobody,dc=mokapi,dc=io')).toBeUndefined()
    expect(ldap.findLdapEntry('Unknown', dn)).toBeUndefined()
  })
})
