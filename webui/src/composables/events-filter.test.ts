import { describe, expect, it } from 'vitest'
import { match, pageOfEvents, type Query } from '../../lib/events'

const incoming = { id: '1', traits: { namespace: 'http', name: 'Petstore', path: '/pet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: '/pet' }, response: { statusCode: 200 } } }
const webhook = { id: '2', traits: { namespace: 'http', name: 'Petstore', webhook: 'newPet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: 'http://receiver/pets' }, response: { statusCode: 200 } } }
const unreachable = { id: '3', traits: { namespace: 'http', name: 'Petstore', webhook: 'newPet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: 'http://receiver/pets' }, error: 'connection refused' } }

const stream = { id: '4', traits: { namespace: 'http', name: 'Chat API', path: '/chat', method: 'GET' }, time: '', data: { request: { method: 'GET', url: '/chat' }, response: { statusCode: 200, headers: { 'Content-Type': 'text/event-stream; charset=utf-8' }, events: [] } } }

const requestWith = (...headers: [name: string, raw: string][]) => ({
  id: '5', traits: { namespace: 'http', name: 'Petstore', path: '/pet', method: 'GET' }, time: '',
  data: { request: { method: 'GET', url: '/pet', parameters: headers.map(([name, raw]) => ({ name, type: 'header', raw })) }, response: { statusCode: 200 } }
})
const responseWith = (headers: Record<string, string>) => ({
  id: '6', traits: { namespace: 'http', name: 'Petstore', path: '/pet', method: 'GET' }, time: '',
  data: { request: { method: 'GET', url: '/pet' }, response: { statusCode: 200, headers } }
})

const query = (http: Query['http']): Query => ({ labels: [], http })

const message = { id: '7', traits: { namespace: 'http', name: 'Chat API', path: '/chat', type: 'stream-message', streamId: '4' }, time: '', data: { index: 1, offset: 0, data: 'hello' } }
const request = { ...stream, traits: { ...stream.traits, type: 'request' } }

describe('match', () => {
  describe('stream messages', () => {
    it('are not part of a query without a streamId, like the dashboard API', () => {
      expect(match(message, { labels: [] })).toBe(false)
      expect(match(message, { labels: [{ name: 'namespace', value: 'http' }] })).toBe(false)
      expect(match(message, { labels: [{ name: 'namespace', value: 'http' }, { name: 'type', value: 'stream-message' }] })).toBe(false)
      expect(match(message, undefined)).toBe(false)
    })

    it('belong to the query of their stream', () => {
      const labels = [{ name: 'namespace', value: 'http' }, { name: 'type', value: 'stream-message' }, { name: 'streamId', value: '4' }]
      expect(match(message, { labels })).toBe(true)
      expect(match(message, { labels: [...labels.slice(0, 2), { name: 'streamId', value: '5' }] })).toBe(false)
    })

    it('are left out of a request query', () => {
      const labels = [{ name: 'namespace', value: 'http' }, { name: 'type', value: 'request' }]
      expect(match(request, { labels })).toBe(true)
      expect(match(message, { labels })).toBe(false)
    })
  })

  describe('stream filter', () => {
    it('keeps only streams when stream is true', () => {
      expect(match(stream, query({ stream: true }))).toBe(true)
      expect(match(incoming, query({ stream: true }))).toBe(false)
      expect(match(unreachable, query({ stream: true }))).toBe(false)
    })

    it('leaves out streams when stream is false', () => {
      expect(match(stream, query({ stream: false }))).toBe(false)
      expect(match(incoming, query({ stream: false }))).toBe(true)
      expect(match(unreachable, query({ stream: false }))).toBe(true)
    })

    it('keeps streams without the filter', () => {
      expect(match(stream, query({ methods: ['GET'] }))).toBe(true)
    })

    it('combines with the webhook filter', () => {
      expect(match(stream, query({ stream: true, webhook: false }))).toBe(true)
      expect(match(stream, query({ stream: true, webhook: true }))).toBe(false)
    })
  })

  describe('webhook filter', () => {
    it('leaves out webhook calls when webhook is false', () => {
      expect(match(webhook, query({ webhook: false }))).toBe(false)
      expect(match(unreachable, query({ webhook: false }))).toBe(false)
    })

    it('keeps incoming requests when webhook is false', () => {
      expect(match(incoming, query({ webhook: false }))).toBe(true)
    })

    it('keeps only webhook calls when webhook is true', () => {
      expect(match(webhook, query({ webhook: true }))).toBe(true)
      expect(match(unreachable, query({ webhook: true }))).toBe(true)
      expect(match(incoming, query({ webhook: true }))).toBe(false)
    })

    it('keeps webhook calls without the filter', () => {
      expect(match(webhook, query({ methods: ['POST'] }))).toBe(true)
      expect(match(webhook, { labels: [{ name: 'webhook', value: 'newPet' }] })).toBe(true)
    })

    it('combines with other http filters', () => {
      expect(match(incoming, query({ webhook: false, statusCode: '200' }))).toBe(true)
      expect(match(incoming, query({ webhook: false, statusCode: '404' }))).toBe(false)
    })
  })

  describe('webhook call without response', () => {
    it('matches no status code', () => {
      expect(match(unreachable, query({ statusCode: '200' }))).toBe(false)
      expect(match(unreachable, query({ statusCode: '5xx' }))).toBe(false)
    })

    it('matches no response header', () => {
      expect(match(unreachable, query({ responseHeaders: [{ name: 'Content-Type', value: '' }] }))).toBe(false)
    })
  })

  describe('request header filter', () => {
    const requestHeaders = (name: string, value: string) => query({ requestHeaders: [{ name, value }] })

    it('matches the exact value', () => {
      expect(match(requestWith(['role', 'admin']), requestHeaders('role', 'admin'))).toBe(true)
      expect(match(requestWith(['role', 'user']), requestHeaders('role', 'admin'))).toBe(false)
    })

    it('does not match part of the value', () => {
      expect(match(requestWith(['role', 'admin']), requestHeaders('role', 'adm'))).toBe(false)
    })

    it('treats regex characters literally', () => {
      expect(match(requestWith(['x', 'abc']), requestHeaders('x', 'a.c'))).toBe(false)
      expect(match(requestWith(['x', 'a.c']), requestHeaders('x', 'a.c'))).toBe(true)
      expect(match(requestWith(['x', 'a(c']), requestHeaders('x', 'a('))).toBe(false)
      expect(match(requestWith(['x', '(']), requestHeaders('x', '('))).toBe(true)
    })

    it('matches the name in a different case', () => {
      expect(match(requestWith(['Content-Type', 'application/json']), requestHeaders('content-type', 'application/json'))).toBe(true)
    })

    it('does not match the value in a different case', () => {
      expect(match(requestWith(['Authorization', 'bearer']), requestHeaders('Authorization', 'Bearer'))).toBe(false)
    })

    it('matches any repeated header', () => {
      const repeated = requestWith(['Accept', 'text/html'], ['Accept', 'application/json'])
      expect(match(repeated, requestHeaders('Accept', 'application/json'))).toBe(true)
      expect(match(requestWith(['Accept', 'text/html']), requestHeaders('Accept', 'application/json'))).toBe(false)
    })

    it('matches a name only with an empty value', () => {
      expect(match(requestWith(['X-Empty', '']), requestHeaders('X-Empty', ''))).toBe(true)
      expect(match(requestWith(['foo', 'bar']), requestHeaders('X-Empty', ''))).toBe(false)
    })
  })

  describe('response header filter', () => {
    const responseHeaders = (name: string, value: string) => query({ responseHeaders: [{ name, value }] })

    it('matches the exact value', () => {
      expect(match(responseWith({ role: 'admin' }), responseHeaders('role', 'admin'))).toBe(true)
      expect(match(responseWith({ role: 'user' }), responseHeaders('role', 'admin'))).toBe(false)
    })

    it('does not match part of the value', () => {
      expect(match(responseWith({ role: 'admin' }), responseHeaders('role', 'adm'))).toBe(false)
    })

    it('treats regex characters literally', () => {
      expect(match(responseWith({ x: 'abc' }), responseHeaders('x', 'a.c'))).toBe(false)
      expect(match(responseWith({ x: 'a.c' }), responseHeaders('x', 'a.c'))).toBe(true)
      expect(match(responseWith({ x: 'a(c' }), responseHeaders('x', 'a('))).toBe(false)
      expect(match(responseWith({ x: '(' }), responseHeaders('x', '('))).toBe(true)
    })

    it('matches the name in a different case', () => {
      expect(match(responseWith({ 'Content-Type': 'application/json' }), responseHeaders('content-type', 'application/json'))).toBe(true)
    })

    it('does not match the value in a different case', () => {
      expect(match(responseWith({ Authorization: 'bearer' }), responseHeaders('Authorization', 'Bearer'))).toBe(false)
    })

    it('matches a name only with an empty value', () => {
      expect(match(responseWith({ 'X-Empty': '' }), responseHeaders('X-Empty', ''))).toBe(true)
      expect(match(responseWith({ foo: 'bar' }), responseHeaders('X-Empty', ''))).toBe(false)
    })
  })
})

describe('pageOfEvents', () => {
  // stored newest first, like the dashboard API returns them
  const events = [5, 4, 3, 2, 1].map(n => ({ id: String(n) }))
  const ids = (items: { id: string }[]) => items.map(e => e.id)

  it('lists the newest first by default', () => {
    const page = pageOfEvents(events, { page: 1, size: 2 })

    expect(ids(page.items)).toEqual(['5', '4'])
    expect(page.total).toBe(5)
  })

  it('lists the newest first for newest', () => {
    expect(ids(pageOfEvents(events, { page: 1, size: 2, order: 'newest' }).items)).toEqual(['5', '4'])
  })

  it('reverses before it pages for oldest', () => {
    expect(ids(pageOfEvents(events, { page: 1, size: 2, order: 'oldest' }).items)).toEqual(['1', '2'])
    expect(ids(pageOfEvents(events, { page: 2, size: 2, order: 'oldest' }).items)).toEqual(['3', '4'])
    expect(ids(pageOfEvents(events, { page: 3, size: 2, order: 'oldest' }).items)).toEqual(['5'])
  })

  it('counts the same total in both orders', () => {
    expect(pageOfEvents(events, { page: 1, size: 2, order: 'oldest' }).total).toBe(5)
    expect(pageOfEvents(events, { page: 1, size: 2, order: 'newest' }).total).toBe(5)
  })

  it('does not change the given events', () => {
    pageOfEvents(events, { page: 1, size: 2, order: 'oldest' })

    expect(ids(events)).toEqual(['5', '4', '3', '2', '1'])
  })
})

describe('match with failed', () => {
  const failure = { status: '404 Not Found', reason: 'no matching endpoint found' }
  const failed = { ...incoming, failure }
  const rejected = { id: '8', traits: { namespace: 'kafka', name: 'Kafka World' }, time: '', data: {}, failure: { status: 'Rejected', reason: 'unknown topic' } }

  it('keeps only the failed events with true', () => {
    expect([incoming, failed, rejected].filter(e => match(e, { labels: [], failed: true }))).toEqual([failed, rejected])
  })

  it('keeps only the other events with false', () => {
    expect([incoming, failed, rejected].filter(e => match(e, { labels: [], failed: false }))).toEqual([incoming])
  })

  it('keeps all events without it', () => {
    expect([incoming, failed, rejected].filter(e => match(e, { labels: [] }))).toHaveLength(3)
  })

  it('works together with the other filters', () => {
    const labels = [{ name: 'namespace', value: 'http' }]
    expect([failed, rejected].filter(e => match(e, { labels, failed: true }))).toEqual([failed])
    expect(match(failed, { labels, failed: true, http: { methods: ['GET'] } })).toBe(false)
  })
})

describe('match with several values of a label', () => {
  const books = { ...incoming, traits: { ...incoming.traits, name: 'Books API' } }
  const chat = { ...incoming, traits: { ...incoming.traits, name: 'Chat API' } }
  const names = [{ name: 'name', value: 'Petstore' }, { name: 'name', value: 'Books API' }]

  it('matches any of the values of one name', () => {
    expect([incoming, books, chat].filter(e => match(e, { labels: names }))).toEqual([incoming, books])
  })

  it('still requires every other name to match', () => {
    const labels = [...names, { name: 'path', value: '/pet' }]
    expect(match(books, { labels })).toBe(true)
    expect(match({ ...books, traits: { ...books.traits, path: '/books' } }, { labels })).toBe(false)
  })
})

describe('match with a list of values', () => {
  const call = (statusCode: number, clientIP: string) => ({
    ...incoming, data: { ...incoming.data, response: { statusCode }, clientIP }
  })
  const calls = [call(200, '10.0.0.1'), call(201, '10.0.0.2'), call(404, '192.168.0.1'), call(500, '192.168.0.2')]
  const statusCodes = (http: Query['http']) => calls.filter(e => match(e, query(http))).map(e => e.data.response.statusCode)

  it('matches one of the status codes', () => {
    expect(statusCodes({ statusCode: '200,404' })).toEqual([200, 404])
    expect(statusCodes({ statusCode: '201, 4xx' })).toEqual([201, 404])
  })

  it('excludes status codes with !', () => {
    expect(statusCodes({ statusCode: '2xx,!201' })).toEqual([200])
    expect(statusCodes({ statusCode: '!200,!404' })).toEqual([201, 500])
  })

  it('ignores an empty entry', () => {
    expect(statusCodes({ statusCode: '200,' })).toEqual([200])
  })

  it('matches one of the client IPs', () => {
    expect(statusCodes({ clientIP: '10.0.0.1,192.168.0.1' })).toEqual([200, 404])
    expect(statusCodes({ clientIP: '10.0.0.0/24,192.168.0.1' })).toEqual([200, 201, 404])
  })

  it('excludes client IPs with !', () => {
    expect(statusCodes({ clientIP: '10.0.0.0/24,!10.0.0.2' })).toEqual([200])
    expect(statusCodes({ clientIP: '!10.0.0.1,!192.168.0.1' })).toEqual([201, 500])
  })
})
