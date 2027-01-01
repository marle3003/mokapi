import { describe, expect, it } from 'vitest'
import {
    bodyOf, formatAgo, groupOf, groupProblems, keyOf, olderErrorCount, overviewState,
    problemHeading, protocolTiles,
} from './overview'

const base = Date.parse('2026-02-14T10:00:00.000Z')
const t = (seconds: number) => new Date(base + seconds * 1000).toISOString()

function event(id: string, seconds: number, traits: Traits, data: unknown, failure?: EventFailure): ServiceEvent {
    return { id, time: t(seconds), traits, data: data as ServiceEvent['data'], ...(failure ? { failure } : {}) }
}

const notFound = { status: '404 Not Found', reason: 'no matching endpoint found' }

const http = (id: string, seconds: number, failure: EventFailure = notFound, path = '/pets', method = 'GET', name = 'Petstore') =>
    event(id, seconds, { namespace: 'http', type: 'request', name, method, path }, { request: { method, url: `http://localhost${path}` } }, failure)

const job = (id: string, seconds: number) =>
    event(id, seconds, { namespace: 'job', name: 'report' }, { tags: { name: 'report' }, schedule: '10m', logs: [] }, { status: 'Error', reason: 'boom' })

const kafka = (id: string, seconds: number, topic: string, key: string) =>
    event(id, seconds, { namespace: 'kafka', type: 'message', name: 'Shop' },
        { topic, key: { value: '', binary: btoa(key) }, error: 'invalid message' }, { status: 'Rejected', reason: 'invalid message' })

describe('groupProblems', () => {
    it('shows equal problems as one row with all times, newest first', () => {
        const problems = groupProblems([http('old', 0), http('new', 60), http('middle', 30)])

        expect(problems).toHaveLength(1)
        expect(problems[0].events.map(e => e.id)).toEqual(['new', 'middle', 'old'])
    })

    it('shows the first violation and groups by the whole reason', () => {
        const rejected = (id: string, seconds: number, reason: string) => event(id, seconds, { namespace: 'kafka', type: 'message', name: 'Shop', topic: 't' },
            { key: {}, validationErrors: [{ path: '/a', message: 'invalid type' }, { path: '/b', message: 'invalid type' }] }, { status: 'Rejected', reason })

        const problems = groupProblems([rejected('a', 0, 'full one'), rejected('b', 1, 'full one'), rejected('c', 2, 'full two')])

        expect(problems.map(p => [p.reason, p.events.length])).toEqual([['/a: invalid type (+1 more)', 1], ['/a: invalid type (+1 more)', 2]])
    })

    it('orders the rows by their latest event', () => {
        const problems = groupProblems([http('a', 0, notFound, '/a'), job('b', 100), http('c', 50, notFound, '/c'), http('a2', 200, notFound, '/a')])

        expect(problems.map(p => p.events[0].id)).toEqual(['a2', 'b', 'c'])
    })

    it.each([
        ['path', http('x', 1, notFound, '/other')],
        ['method', http('x', 1, notFound, '/pets', 'POST')],
        ['service', http('x', 1, notFound, '/pets', 'GET', 'Books')],
        ['status', http('x', 1, { ...notFound, status: '400 Bad Request' })],
        ['reason', http('x', 1, { ...notFound, reason: 'another' })],
    ])('keeps problems that differ in their %s apart', (_, other) => {
        expect(groupProblems([http('a', 0), other])).toHaveLength(2)
    })

    it('leaves out events that did not fail', () => {
        expect(groupProblems([event('ok', 0, { namespace: 'http', path: '/a', method: 'GET' }, { request: {} })])).toEqual([])
    })

    it('describes a row with method badge, title, service, status and reason', () => {
        const [problem] = groupProblems([http('a', 0)])

        expect(problem).toMatchObject({
            protocol: 'http', label: 'HTTP', method: 'GET', title: '/pets', service: 'Petstore',
            status: '404 Not Found', reason: 'no matching endpoint found', tone: 'warning',
        })
    })

    it('marks every status but 4xx as an error', () => {
        const [server] = groupProblems([http('a', 0, { status: '500 Internal Server Error', reason: '' })])
        const [run] = groupProblems([job('j', 0)])

        expect(server.tone).toBe('error')
        expect(run.tone).toBe('error')
    })

    it('takes the title of a request without endpoint from the request, its traits have no path', () => {
        const problems = groupProblems([event('x', 0, { namespace: 'http', type: 'request' },
            { request: { method: 'DELETE', url: 'http://localhost/nothing' } }, notFound)])

        expect(problems[0]).toMatchObject({ method: 'DELETE', title: 'http://localhost/nothing', service: undefined })
    })

    it('names the service of a job after the job', () => {
        expect(groupProblems([job('j', 0)])[0]).toMatchObject({ label: 'Job', title: 'report (every 10m)', service: 'report', method: undefined })
    })

    it('has a title for the protocols without method badge', () => {
        const message = event('k', 0, { namespace: 'kafka', type: 'message', name: 'Shop' }, { topic: 'orders', key: {}, error: 'x' }, { status: 'Rejected', reason: 'x' })

        expect(groupProblems([message])[0]).toMatchObject({ label: 'Kafka', title: 'orders', method: undefined, service: 'Shop' })
    })

    it('shows Kafka messages with different keys as one row of their topic', () => {
        const problems = groupProblems([kafka('a', 0, 'orders', '1'), kafka('b', 1, 'orders', '2'), kafka('c', 2, 'payments', '1')])

        expect(problems.map(p => [p.title, p.events.length])).toEqual([['payments', 1], ['orders', 2]])
    })

    it('finds the row of an event', () => {
        const problems = groupProblems([http('a', 0), job('j', 1)])

        expect(groupOf(problems, 'a')?.title).toBe('/pets')
        expect(groupOf(problems, 'gone')).toBeUndefined()
        expect(groupOf(problems, undefined)).toBeUndefined()
    })
})

describe('overview state', () => {
    const loaded = { loaded: true, loadFailed: false, activeServices: ['http'], problems: 0, requests: 3, olderErrors: 0, jobRuns: 0 }

    it.each([
        ['claims nothing before the data is there', { loaded: false, requests: 0 }, 'loading'],
        ['holds problems back while the rest is loading', { loaded: false, problems: 2 }, 'loading'],
        ['lists problems when the rest could not be loaded', { loaded: false, loadFailed: true, problems: 2 }, 'problems'],
        ['claims nothing without problems when the rest could not be loaded', { loaded: false, loadFailed: true }, 'loading'],
        ['lists problems', { problems: 2 }, 'problems'],
        ['has no problems when there was traffic', {}, 'none'],
        ['waits while all counters are 0', { requests: 0 }, 'waiting'],
        ['has problems when only failed events exist', { requests: 0, problems: 1 }, 'problems'],
        ['has no problems when only jobs ran', { requests: 0, jobRuns: 1 }, 'none'],
        ['has no problems when only errors were counted', { requests: 0, olderErrors: 1 }, 'none'],
        ['has no service', { activeServices: [], requests: 0 }, 'no-service'],
        ['lists the problems of scripts without a service', { activeServices: [], problems: 1 }, 'problems'],
        ['shows the runs of scripts without a service', { activeServices: [], requests: 0, jobRuns: 2 }, 'none'],
    ])('%s', (_, change, expected) => {
        expect(overviewState({ ...loaded, ...change })).toBe(expected)
    })

    it.each([
        ['problems', 3, '3 problems'],
        ['problems', 1, '1 problem'],
        ['none', 0, 'No problems'],
        ['waiting', 0, 'Waiting for traffic'],
    ] as const)('has the heading of %s (%i)', (state, count, expected) => {
        expect(problemHeading(state, count)).toBe(expected)
    })

    it('counts the errors of the HTTP and WebSocket counters', () => {
        const services = [{ type: 'http', metrics: { requests_errors_total: 2 } }, { type: 'kafka', metrics: {} }] as unknown as Service[]
        const websocket = [{ name: 'websocket_messages_error_total{service="a"}', value: '3' }] as unknown as Metric[]

        expect(olderErrorCount(services, websocket)).toBe(5)
    })
})

describe('protocolTiles', () => {
    const services = [
        { type: 'http', metrics: { requests_total: 40, request_timestamp: 100 } },
        { type: 'http', metrics: { requests_total: 7, request_timestamp: 300 } },
        { type: 'kafka', metrics: { messages_total: 0, message_timestamp: 0 } },
    ] as unknown as Service[]

    it('has a tile per active protocol with count, failed events and last activity', () => {
        const problems = groupProblems([http('a', 0), http('b', 1), http('c', 2, notFound, '/c')])

        const tiles = protocolTiles(['kafka', 'http'], services, { runs: 0 }, problems)

        expect(tiles).toEqual([
            { type: 'http', label: 'HTTP requests', count: 47, failed: 3, lastActivity: 300 },
            { type: 'kafka', label: 'Kafka messages', count: 0, failed: 0, lastActivity: undefined },
        ])
    })

    it('has a tile for jobs that ran', () => {
        const tiles = protocolTiles([], [], { runs: 4, lastRun: 200 }, groupProblems([job('j', 0)]))

        expect(tiles).toEqual([{ type: 'jobs', label: 'Job runs', count: 4, failed: 1, lastActivity: 200 }])
    })

    it('has a jobs tile for a failed run even if no run is counted', () => {
        expect(protocolTiles([], [], { runs: 0 }, groupProblems([job('j', 0)])).map(t => t.type)).toEqual(['jobs'])
    })
})

describe('keyOf', () => {
    // a stored message whose handler failed has its key in `value`
    it('is the key of an accepted message whose handler failed', () => {
        const stored = (id: string, key: string) => event(id, 0, { namespace: 'kafka', type: 'message', name: 'Shop' },
            { topic: 'orders', key: { value: key } }, { status: 'Script error', reason: 'boom' })

        expect(keyOf(stored('a', '4711'))).toBe('4711')
        expect(groupProblems([stored('a', '4711'), stored('b', '4712')])).toHaveLength(1)
    })

    it('is the key of a Kafka message, also of a rejected one that has it only in binary', () => {
        expect(keyOf(kafka('a', 0, 'orders', '4711'))).toBe('4711')
    })

    it.each([
        ['a message without a key', event('a', 0, { namespace: 'kafka', type: 'message' }, { topic: 'orders', key: null })],
        ['a Kafka request', event('a', 0, { namespace: 'kafka', type: 'request' }, { header: { requestName: 'Fetch' } })],
        ['another protocol', http('a', 0)],
    ])('is missing for %s', (_, other) => {
        expect(keyOf(other)).toBeUndefined()
    })
})

describe('formatting', () => {
    it.each([[59, '59 s ago'], [60, '1 min ago'], [2280, '38 min ago'], [3600, '1 h ago'], [90000, '1 d ago']])(
        'says how long ago it was in the largest unit, %i s', (seconds, expected) => {
            expect(formatAgo(t(0), base + seconds * 1000)).toBe(expected)
        })

    it('says just now for the last seconds', () => {
        const now = base + 100_000

        expect(formatAgo(t(98), now)).toBe('just now')
        expect(formatAgo(t(92), now)).toBe('8 s ago')
        expect(formatAgo(t(40), now)).toBe('1 min ago')
        // a clock that runs ahead
        expect(formatAgo(t(200), now)).toBe('just now')
    })
})

describe('bodyOf', () => {
    it('is the request body of an HTTP request with its content type', () => {
        const e = event('a', 0, { namespace: 'http' }, { request: { body: '{}', contentType: 'application/json' } })

        expect(bodyOf(e)).toEqual({ content: '{}', contentType: 'application/json' })
    })

    it.each([
        ['kafka', { message: { value: '{"a":1}' } }, 'application/json'],
        ['mqtt', { message: { binary: btoa('plain') } }, 'text/plain'],
        ['websocket', { message: { value: 'hi' } }, 'text/plain'],
    ])('is the value of a %s message', (namespace, data, contentType) => {
        expect(bodyOf(event('a', 0, { namespace, type: 'message' }, data))?.contentType).toBe(contentType)
    })

    it.each([
        ['ldap', {}],
        ['job', {}],
        ['http', { request: { method: 'GET' } }],
        ['kafka', { message: {} }],
    ])('is missing for %s without one', (namespace, data) => {
        expect(bodyOf(event('a', 0, { namespace, type: namespace === 'kafka' ? 'message' : 'request' }, data))).toBeUndefined()
    })
})
