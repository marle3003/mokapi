import { beforeAll, describe, expect, it, vi } from 'vitest'
import { parseSearchKey, searchKey, searchKeyOf, searchTarget, type SearchTarget } from './search-key'

const item = (params: Record<string, string>) => ({ params })

describe('searchTarget', () => {
  it.each<[string, Record<string, string>, SearchTarget]>([
    ['a request', { type: 'event', id: 'e1', 'traits.namespace': 'http', 'traits.type': 'request' }, { kind: 'event', namespace: 'http', id: 'e1' }],
    ['a job run', { type: 'event', id: 'j1', 'traits.namespace': 'job' }, { kind: 'event', namespace: 'job', id: 'j1' }],
    ['a log entry of Mokapi, which has no namespace', { type: 'event', id: 'l1', 'traits.type': 'log' }, { kind: 'event', namespace: '', id: 'l1' }],
    ['a file', { type: 'config', id: 'c1', source: 'OpenAPI' }, { kind: 'config', id: 'c1' }],
    ['an HTTP service', { type: 'http', service: 'Petstore' }, { kind: 'service', protocol: 'http', service: 'Petstore' }],
    ['a Kafka service', { type: 'kafka', service: 'Orders' }, { kind: 'service', protocol: 'kafka', service: 'Orders' }],
    ['an HTTP path without a method', { type: 'http', service: 'Petstore', path: '/pet/{petId}', methods: 'GET,POST' }, { kind: 'path', service: 'Petstore', path: '/pet/{petId}' }],
    ['an HTTP operation', { type: 'http', service: 'Petstore', path: '/pet', method: 'POST' }, { kind: 'path', service: 'Petstore', path: '/pet', method: 'POST' }],
    ['a Kafka topic', { type: 'kafka', service: 'Orders', topic: 'order-topic' }, { kind: 'entry', protocol: 'kafka', service: 'Orders', name: 'order-topic' }],
    ['an MQTT topic', { type: 'mqtt', service: 'Home', topic: 'sensors/{id}/data' }, { kind: 'entry', protocol: 'mqtt', service: 'Home', name: 'sensors/{id}/data' }],
    ['a WebSocket channel', { type: 'websocket', service: 'Chat', channel: '/chats/{room}' }, { kind: 'entry', protocol: 'websocket', service: 'Chat', name: '/chats/{room}' }],
    ['a mailbox', { type: 'mail', service: 'Mail Server', mailbox: 'alice@example.com' }, { kind: 'entry', protocol: 'mail', service: 'Mail Server', name: 'alice@example.com' }],
    ['an LDAP entry', { type: 'ldap', service: 'HR', entry: 'uid=a,dc=example' }, { kind: 'entry', protocol: 'ldap', service: 'HR', name: 'uid=a,dc=example' }],
    ['the root entry of a directory, which has an empty DN', { type: 'ldap', service: 'HR', entry: '' }, { kind: 'entry', protocol: 'ldap', service: 'HR', name: '' }],
  ])('is found for %s', (_, params, target) => {
    expect(searchTarget(item(params))).toEqual(target)
  })

  it.each<[string, Record<string, string>]>([
    ['an unknown type', { type: 'other', service: 'x' }],
    ['no type', {}],
    ['an event without an id', { type: 'event' }],
    ['a file without an id', { type: 'config' }],
    ['a service result without a service', { type: 'kafka', topic: 'orders' }],
  ])('is none for %s', (_, params) => {
    expect(searchTarget(item(params))).toBeUndefined()
    expect(searchKey(item(params))).toBeUndefined()
  })
})

describe('the key of a result', () => {
  it('describes the result', () => {
    expect(searchKeyOf({ kind: 'event', namespace: 'http', id: 'e1' })).toBe('event:http:e1')
    expect(searchKeyOf({ kind: 'config', id: 'c1' })).toBe('config:c1')
    expect(searchKeyOf({ kind: 'service', protocol: 'kafka', service: 'Orders' })).toBe('kafka:Orders')
    expect(searchKeyOf({ kind: 'path', service: 'Pet store', path: '/pet', method: 'GET' })).toBe('http:Pet%20store:GET:%2Fpet')
    expect(searchKeyOf({ kind: 'entry', protocol: 'kafka', service: 'Orders', name: 'order-topic' })).toBe('kafka:Orders:order-topic')
  })

  it('has an empty method for a path', () => {
    expect(searchKeyOf({ kind: 'path', service: 'Petstore', path: '/pet' })).toBe('http:Petstore::%2Fpet')
  })

  it('has an empty namespace for a log entry of Mokapi', () => {
    expect(searchKeyOf({ kind: 'event', namespace: '', id: 'l1' })).toBe('event::l1')
  })

  it('differs for the path and the operations of the path', () => {
    const keys = [undefined, 'GET', 'POST'].map(method => searchKeyOf({ kind: 'path', service: 'Petstore', path: '/pet', method }))
    expect(new Set(keys).size).toBe(3)
  })

  it('is the key of the target of the result', () => {
    const result = item({ type: 'kafka', service: 'Orders', topic: 'order-topic' })
    expect(searchKey(result)).toBe(searchKeyOf(searchTarget(result)!))
  })
})

describe('parseSearchKey', () => {
  const targets: [string, SearchTarget][] = [
    ['an event', { kind: 'event', namespace: 'http', id: 'e1' }],
    ['a log entry without a namespace', { kind: 'event', namespace: '', id: 'l1' }],
    ['a file', { kind: 'config', id: 'c1' }],
    ['a service of every protocol', { kind: 'service', protocol: 'websocket', service: 'Chat' }],
    ['a path', { kind: 'path', service: 'Petstore', path: '/pet' }],
    ['an operation', { kind: 'path', service: 'Petstore', path: '/pet', method: 'DELETE' }],
    ['a topic', { kind: 'entry', protocol: 'mqtt', service: 'Home', name: 'a/b' }],
    ['the root entry of a directory', { kind: 'entry', protocol: 'ldap', service: 'HR', name: '' }],
    ['names with a slash, a colon, a percent sign and spaces', { kind: 'path', service: 'a:b %20 c/d', path: '/x:y/100%/{id}?q=1#top', method: 'GET' }],
    ['a DN with the characters of a key', { kind: 'entry', protocol: 'ldap', service: 'HR:1', name: 'cn=Doe\\, John:x,ou=a%b' }],
    ['non-ASCII names', { kind: 'entry', protocol: 'kafka', service: 'Bestellungen ü', name: 'café/✓' }],
  ]

  it.each(targets)('reads the key of %s back', (_, target) => {
    expect(parseSearchKey(searchKeyOf(target))).toEqual(target)
  })

  it.each([
    ['an empty key', ''],
    ['an unknown kind', 'unknown:x'],
    ['an event without an id', 'event:http:'],
    ['an event with a part too many', 'event:http:e1:x'],
    ['a file without an id', 'config:'],
    ['a service without a name', 'kafka:'],
    ['an HTTP key with three parts', 'http:Petstore:GET'],
    ['an HTTP path without a path', 'http:Petstore:GET:'],
    ['an entry with a part too many', 'kafka:Orders:topic:more'],
    ['a malformed percent sequence', 'kafka:Orders:%E0%A4%A'],
  ])('is none for %s', (_, key) => {
    expect(parseSearchKey(key)).toBeUndefined()
  })
})

describe('every result of the search mock', () => {
  let items: SearchItem[]

  beforeAll(async () => {
    // mail.ts calls `open` when it is evaluated
    vi.stubGlobal('open', () => 'icon')
    const { search } = await import('../../e2e/mocks/search')
    const outcome = search({ q: '', limit: 1000 })
    items = (outcome.body as { results: SearchItem[] }).results
  })

  it('has a key that is unique and leads back to the target', () => {
    expect(items.length).toBeGreaterThan(50)
    const keys = items.map(searchKey)
    expect(keys.every(key => key !== undefined)).toBe(true)
    expect(new Set(keys).size).toBe(items.length)
    items.forEach(result => expect(parseSearchKey(searchKey(result)!)).toEqual(searchTarget(result)))
  })

  it('covers the services and the entries of every protocol, files and events', () => {
    const kinds = new Set(items.map(searchTarget).map(t => t!.kind === 'service' || t!.kind === 'entry' ? `${t!.kind}:${t!.protocol}` : t!.kind))
    expect([...kinds].sort()).toEqual([
      'config', 'entry:kafka', 'entry:ldap', 'entry:mail', 'entry:mqtt', 'entry:websocket', 'event', 'path',
      'service:http', 'service:kafka', 'service:ldap', 'service:mail', 'service:mqtt', 'service:websocket',
    ])
  })
})
