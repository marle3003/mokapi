import { beforeAll, describe, expect, it, vi } from 'vitest'
import { searchRow, matchParts, metaLine, urlWithoutHost } from './search-row'
import type { SearchResultItem } from './search'
import type { SearchRow } from './search-row'
import { rowFailure } from './event-failure'

const time = '2026-02-13T09:00:00Z'
const now = Date.parse('2026-02-13T12:00:00Z')

const definition = (type: string, title: string, params: Record<string, string>, more: Partial<SearchResultItem> = {}): SearchResultItem =>
  ({ type, title, fragments: [], params: { type: type.toLowerCase(), ...params }, ...more })

function recorded(event: Partial<ServiceEvent> & { traits: Record<string, string> }, title: string, more: Partial<SearchResultItem> = {}): SearchResultItem {
  const traitParams = Object.fromEntries(Object.entries(event.traits).map(([name, value]) => [`traits.${name}`, value]))
  return {
    type: 'Event', title, domain: event.traits.name, time, fragments: [], params: { type: 'event', id: 'e1', ...traitParams },
    event: { id: 'e1', time, data: {} as ServiceEvent['data'], ...event } as ServiceEvent, ...more,
  }
}

const httpRequest = (statusCode: number, failure?: EventFailure, url = 'http://localhost:8080/pet/11?status=a&b=c') => recorded({
  traits: { namespace: 'http', type: 'request', name: 'Petstore', method: 'GET', path: '/pet/{petId}' },
  data: { request: { method: 'GET', url }, response: { statusCode } } as unknown as ServiceEvent['data'],
  failure,
}, url)

const rowOf = (item: SearchResultItem) => searchRow(item, now)!

describe('the row of a recorded HTTP request', () => {
  it('has the method as badge and path and query as title, the host is in the tooltip', () => {
    const row = rowOf(httpRequest(200))

    expect(row).toMatchObject({ key: 'event:http:e1', badge: 'GET', method: 'GET', title: '/pet/11?status=a&b=c', tooltip: 'http://localhost:8080/pet/11?status=a&b=c' })
  })

  it('has its status, neutral if the request succeeded', () => {
    expect(rowOf(httpRequest(200)).status).toEqual({ text: '200', tone: undefined })
    expect(rowOf(httpRequest(200)).reason).toBeUndefined()
  })

  it('has the reason of a failure in place of the second line, in the color of the failure', () => {
    const row = rowOf(httpRequest(404, { status: '404 Not Found', reason: 'no configuration was found for HTTP status code 404' }))

    expect(row.status).toEqual({ text: '404', tone: 'warning' })
    expect(row.reason).toEqual({ text: 'no configuration was found for HTTP status code 404', tone: 'warning' })
  })

  it('has an error tone for a server error', () => {
    const row = rowOf(httpRequest(500, { status: '500 Internal Server Error', reason: 'script failed' }))

    expect(row.status?.tone).toBe('error')
    expect(row.reason?.tone).toBe('error')
  })

  it('names a script error in the reason, the status stays neutral because the client may have got a normal response', () => {
    const row = rowOf(httpRequest(200, { status: 'Script error', reason: 'x is not defined' }))

    expect(row.status).toEqual({ text: '200', tone: undefined })
    expect(row.reason).toEqual({ text: 'Script error: x is not defined', tone: 'error' })
  })

  it('has the first violation as the reason of a failed validation', () => {
    const failure = { status: '500 Internal Server Error', reason: '1 validation error:\n\t- /name: invalid type (type)' }
    const item = httpRequest(500, failure)
    item.event!.data = { ...item.event!.data, validationErrors: [{ location: 'request.body', path: '/name', message: 'invalid type' }] } as ServiceEvent['data']

    expect(rowOf(item).reason?.text).toBe('/name: invalid type')
  })

  it('has no reason for a failure without one, which the status says', () => {
    expect(rowOf(httpRequest(500, { status: '500 Internal Server Error', reason: '' })).reason).toBeUndefined()
  })

  it('has time, service and the matched text in the second line', () => {
    const row = rowOf({ ...httpRequest(200), fragments: ['status=<mark>available</mark>'] })

    expect(row.time).toMatch(/^\d\d:\d\d:\d\d$/)
    expect(row.service).toBe('Petstore')
    expect(row.matches).toEqual([{ text: 'status=', marked: false }, { text: 'available', marked: true }])
  })

  it('shows the date of an older request', () => {
    expect(searchRow(httpRequest(200), Date.parse('2026-03-01T12:00:00Z'))!.time).toMatch(/^\d\d-\d\d \d\d:\d\d:\d\d$/)
  })

  it('has the method and the path of a request that a script sends, with the badge of its method', () => {
    const item = recorded({
      traits: { namespace: 'http', type: 'client', name: 'script.js' },
      data: { request: { method: 'POST', url: 'https://example.org/api?x=1' } } as unknown as ServiceEvent['data'],
    }, 'https://example.org/api?x=1')

    expect(rowOf(item)).toMatchObject({ badge: 'POST', title: '/api?x=1', tooltip: 'https://example.org/api?x=1' })
  })
})

describe('the row of another event', () => {
  const kafkaMessage = (failure?: EventFailure) => recorded({
    traits: { namespace: 'kafka', type: 'message', name: 'Orders', topic: 'orders' },
    data: { topic: 'orders', key: { value: 'k1' }, error: failure ? 'rejected' : undefined } as unknown as ServiceEvent['data'],
    failure,
  }, 'k1')

  it('has the protocol as badge and the title of the timeline', () => {
    expect(rowOf(kafkaMessage())).toMatchObject({ key: 'event:kafka:e1', badge: 'Kafka', title: 'orders key k1', service: 'Orders', method: undefined })
    expect(rowOf(kafkaMessage()).status).toBeUndefined()
  })

  it('has its status and reason if it was rejected', () => {
    const row = rowOf(kafkaMessage({ status: 'Rejected', reason: 'value does not match the schema' }))

    expect(row.status).toEqual({ text: 'Rejected', tone: 'error' })
    expect(row.reason).toEqual({ text: 'value does not match the schema', tone: 'error' })
  })

  it('has the badge Job for a job run, which has no service', () => {
    const run = recorded({
      traits: { namespace: 'job' },
      data: { schedule: '5s', tags: { name: 'cleanup' }, duration: 1 } as unknown as ServiceEvent['data'],
    }, 'cleanup', { domain: 'Job Execution' })

    expect(rowOf(run)).toMatchObject({ key: 'event:job:e1', badge: 'Job', service: undefined })
    expect(rowOf(run).title).toContain('cleanup')
  })

  it('has the title of the result for a log entry, with the badge Log and no status', () => {
    const entry = recorded({ traits: { namespace: 'http', type: 'log', level: 'error', name: 'Petstore' }, data: { level: 'error', message: 'boom' } as unknown as ServiceEvent['data'] },
      'error: boom')

    expect(rowOf(entry)).toMatchObject({ badge: 'Log', title: 'error: boom', service: 'Petstore' })
    expect(rowOf(entry).status).toBeUndefined()
  })

  it('has a log entry of Mokapi without a namespace', () => {
    const entry = recorded({ traits: { type: 'log', level: 'info' }, data: { level: 'info', message: 'ready' } as unknown as ServiceEvent['data'] }, 'info: ready', { domain: undefined })

    expect(rowOf(entry)).toMatchObject({ key: 'event::e1', badge: 'Log', title: 'info: ready', service: undefined })
  })
})

describe('the row of an event that is no longer kept', () => {
  const gone = (item: SearchResultItem): SearchResultItem => ({ ...item, event: undefined })

  it('falls back to its title, the method and the protocol, without status and reason', () => {
    const request = rowOf(gone(httpRequest(404, { status: '404 Not Found', reason: 'x' })))

    expect(request).toMatchObject({ badge: 'GET', method: 'GET', title: '/pet/11?status=a&b=c', tooltip: 'http://localhost:8080/pet/11?status=a&b=c', service: 'Petstore' })
    expect(request.status).toBeUndefined()
    expect(request.reason).toBeUndefined()
  })

  it('has the protocol for a message', () => {
    const message = gone(recorded({ traits: { namespace: 'mqtt', type: 'message', name: 'Home' } }, 'sensors/1/data'))

    expect(rowOf(message)).toMatchObject({ badge: 'MQTT', title: 'sensors/1/data', service: 'Home' })
  })

  it('has the badge Job for a job run', () => {
    expect(rowOf(gone(recorded({ traits: { namespace: 'job' } }, 'cleanup', { domain: 'Job Execution' })))).toMatchObject({ badge: 'Job', service: undefined })
  })

  it('has the badge Log for a log entry', () => {
    expect(rowOf(gone(recorded({ traits: { namespace: 'http', type: 'log' } }, 'warn: x'))).badge).toBe('Log')
  })

  it('has an event of an unknown namespace as plain event', () => {
    expect(rowOf(recorded({ traits: { namespace: 'other', name: 'X' } }, 'something'))).toMatchObject({ badge: 'Event', title: 'something' })
  })
})

describe('the row of a definition', () => {
  it('has the badge API for a service of every protocol', () => {
    const service = rowOf(definition('HTTP', 'Petstore', { service: 'Petstore' }))

    expect(service).toMatchObject({ key: 'http:Petstore', badge: 'API', title: 'Petstore' })
    expect(service.service).toBeUndefined()
    expect(rowOf(definition('Kafka', 'Orders', { service: 'Orders' })).badge).toBe('API')
  })

  it('has the badge HTTP for a path and its service in the second line', () => {
    const row = rowOf(definition('HTTP', '/pet/{petId}', { service: 'Petstore', path: '/pet/{petId}' }, { domain: 'Petstore' }))

    expect(row).toMatchObject({ key: 'http:Petstore::%2Fpet%2F%7BpetId%7D', badge: 'HTTP', method: undefined, title: '/pet/{petId}', service: 'Petstore' })
  })

  it('has the method as badge for an operation, without a status', () => {
    const row = rowOf(definition('HTTP', '/pet', { service: 'Petstore', path: '/pet', method: 'POST' }, { domain: 'Petstore' }))

    expect(row).toMatchObject({ badge: 'POST', method: 'POST', title: '/pet' })
    expect(row.status).toBeUndefined()
  })

  it.each([
    ['Kafka', 'kafka', { topic: 'order-topic' }, 'Kafka'],
    ['MQTT', 'mqtt', { topic: 'sensors/{id}' }, 'MQTT'],
    ['Websocket', 'websocket', { channel: '/chat' }, 'WebSocket'],
    ['Mail', 'mail', { mailbox: 'a@b.c' }, 'Mail'],
    ['LDAP', 'ldap', { entry: 'cn=a' }, 'LDAP'],
  ])('has the protocol as badge for the entry of %s', (type, protocol, params, badge) => {
    const row = rowOf(definition(type, 'Topic x', { type: protocol, service: 'Svc', ...params }, { domain: 'Svc' }))

    expect(row).toMatchObject({ badge, title: 'Topic x', service: 'Svc' })
  })

  it('has the title Root entry for the root entry of a directory', () => {
    const row = rowOf(definition('LDAP', 'Root entry', { service: 'HR', entry: '' }, { domain: 'HR' }))

    expect(row).toMatchObject({ key: 'ldap:HR:', badge: 'LDAP', title: 'Root entry' })
  })

  it('has the matched text, or the description if nothing matched', () => {
    const matched = definition('HTTP', 'Petstore', { service: 'Petstore' }, { fragments: ['A <mark>pet</mark> store', 'for <mark>pet</mark> lovers'], description: 'A sample' })
    const unmatched = definition('HTTP', 'Petstore', { service: 'Petstore' }, { description: 'A sample pet store' })

    expect(rowOf(matched).matches.map(m => m.text).join('')).toBe('A pet store ... for pet lovers')
    expect(rowOf(unmatched).matches).toEqual([{ text: 'A sample pet store', marked: false }])
  })

  it('has no time', () => {
    expect(rowOf(definition('HTTP', 'Petstore', { service: 'Petstore' })).time).toBeUndefined()
  })
})

describe('the row of a file', () => {
  const file = (title: string) => definition('Config', title, { id: 'c1', source: 'OpenAPI' }, { domain: 'FILE' })

  it('has its name as title and the full path in the tooltip', () => {
    expect(rowOf(file('file:///Users/anna/mocks/petstore.yaml'))).toMatchObject({
      key: 'config:c1', badge: 'File', title: 'petstore.yaml', tooltip: 'file:///Users/anna/mocks/petstore.yaml', service: 'OpenAPI',
    })
  })

  it('has the whole URL as title if it has no file name', () => {
    expect(rowOf(file('https://example.org/')).title).toBe('https://example.org/')
  })
})

describe('the row of a result without a view', () => {
  it('is none', () => {
    expect(searchRow(definition('Other', 'x', { type: 'other' }), now)).toBeUndefined()
  })
})

describe('metaLine', () => {
  const row = (parts: Partial<SearchRow>): SearchRow => ({ key: 'k', badge: 'API', title: 't', tooltip: 't', matches: [], ...parts })

  it('has time and service, the matched text follows on its own', () => {
    expect(metaLine(row({ time: '09:00:00', service: 'Petstore' }))).toBe('09:00:00 · Petstore')
  })

  it('leaves out what a result does not have', () => {
    expect(metaLine(row({ service: 'Petstore' }))).toBe('Petstore')
    expect(metaLine(row({ time: '09:00:00' }))).toBe('09:00:00')
    expect(metaLine(row({}))).toBe('')
  })
})

describe('urlWithoutHost', () => {
  it('keeps path and query', () => {
    expect(urlWithoutHost('http://localhost:8080/a/b?x=1&y=2')).toBe('/a/b?x=1&y=2')
    expect(urlWithoutHost('https://example.org')).toBe('/')
  })

  it('leaves what is not an URL', () => {
    expect(urlWithoutHost('/already/a/path?x=1')).toBe('/already/a/path?x=1')
    expect(urlWithoutHost('')).toBe('')
  })
})

describe('matchParts', () => {
  it('splits the text at the marks and reads the characters of HTML back', () => {
    expect(matchParts(['a &lt;b&gt; <mark>c&amp;d</mark> &#34;e&#34; &#39;f&#39;'])).toEqual([
      { text: 'a <b> ', marked: false }, { text: 'c&d', marked: true }, { text: ' "e" \'f\'', marked: false },
    ])
  })

  it('separates the fragments', () => {
    expect(matchParts(['one', 'two'])).toEqual([{ text: 'one ... two', marked: false }])
  })

  it('is empty without a fragment', () => {
    expect(matchParts([])).toEqual([])
    expect(matchParts(undefined)).toEqual([])
  })
})

describe('every result of the search mock', () => {
  let items: SearchResultItem[]

  beforeAll(async () => {
    vi.stubGlobal('open', () => 'icon')
    const { search } = await import('../../e2e/mocks/search')
    items = (search({ q: '', limit: 1000 }).body as { results: SearchResultItem[] }).results
  })

  it('has a row with a badge and a title, and only an event has a status', () => {
    expect(items.length).toBeGreaterThan(50)
    for (const item of items) {
      const row = searchRow(item, Date.now())!
      expect(row.badge, item.title).not.toBe('')
      expect(row.title, item.title).not.toBe('')
      if (item.params.type !== 'event') {
        expect(row.status, item.title).toBeUndefined()
        expect(row.reason, item.title).toBeUndefined()
      }
    }
  })

  it('has the reason of every failed event', () => {
    const failed = items.filter(item => item.event?.failure?.reason)
    expect(failed.length).toBeGreaterThan(3)
    for (const item of failed) {
      const reason = rowFailure(item.event!)!.reason
      expect(searchRow(item, Date.now())!.reason?.text, item.title).toContain(reason.split('\n')[0].slice(0, 20))
    }
  })
})
