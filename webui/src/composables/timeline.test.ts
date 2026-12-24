import { describe, expect, it } from 'vitest'
import {
    buildTimeline, eventProtocol, filterChains, formatOffset, formatTime, fullViewOf, scriptLabel, pageOfChains, panelKind, timelineProtocols,
    type TimelineChain,
} from './timeline'

// Time of an event: `t(1500)` is 1.5 s after the base time.
const base = Date.parse('2026-02-14T10:00:00.000Z')
const t = (ms: number) => new Date(base + ms).toISOString()

function event(id: string, ms: number, traits: Traits, data: unknown = {}, causedBy?: string): ServiceEvent {
    return { id, time: t(ms), traits, data: data as ServiceEvent['data'], ...(causedBy ? { causedBy } : {}) }
}

const http = (id: string, ms: number, causedBy?: string) =>
    event(id, ms, { namespace: 'http', type: 'request', name: 'Shop', method: 'POST', path: '/orders' }, {
        request: { method: 'POST', url: 'http://127.0.0.1/orders' }, response: { statusCode: 201 }, duration: 5,
    }, causedBy)
const kafka = (id: string, ms: number, causedBy?: string, script = '/scripts/orders.js') =>
    event(id, ms, { namespace: 'kafka', type: 'message', name: 'Shop', topic: 'order.created' }, {
        topic: 'order.created', key: { value: '4711' }, script,
    }, causedBy)
const mqtt = (id: string, ms: number, causedBy?: string) =>
    event(id, ms, { namespace: 'mqtt', type: 'message', name: 'Sensors', topic: 'sensors/temp' }, {
        topic: 'sensors/temp', script: 'bridge.js',
    }, causedBy)

function ids(chain: TimelineChain) {
    return [chain.root.event.id, ...chain.effects.map(row => row.event.id)]
}

describe('buildTimeline', () => {
    it('has a title for a mail without subject and sender', () => {
        const [chain] = buildTimeline([event('a', 0, { namespace: 'mail', name: 'Mail' }, { from: '', subject: '', error: 'rejected' })])

        expect(chain.root.title).toBe('(no subject)')
    })

    it('takes the title of a request without endpoint from the request', () => {
        const [chain] = buildTimeline([event('a', 0, { namespace: 'http', type: 'request' },
            { request: { method: 'GET', url: 'http://127.0.0.1/nothing' } })])

        expect(chain.root).toMatchObject({ title: 'GET http://127.0.0.1/nothing', method: 'GET', target: 'http://127.0.0.1/nothing' })
    })

    it('makes an event without a cause a root, newest first', () => {
        const chains = buildTimeline([http('old', 0), http('new', 5000)])

        expect(chains.map(chain => chain.root.event.id)).toEqual(['new', 'old'])
        expect(chains[0].effects).toEqual([])
        expect(chains[0].count).toBe(1)
    })

    it('lists the effects of a root below it, oldest first, with depth', () => {
        // the API lists newest first
        const chains = buildTimeline([
            mqtt('mqtt', 14, 'kafka'),
            http('late', 2000, 'root'),
            kafka('kafka', 4, 'root'),
            http('root', 0),
        ])

        expect(chains).toHaveLength(1)
        expect(ids(chains[0])).toEqual(['root', 'kafka', 'mqtt', 'late'])
        expect(chains[0].effects.map(row => row.depth)).toEqual([1, 2, 1])
        expect(chains[0].count).toBe(4)
    })

    it('shows the offset of an effect to the root, not to its parent', () => {
        const [chain] = buildTimeline([
            kafka('kafka', 4, 'root'),
            mqtt('mqtt', 14, 'kafka'),
            http('late', 2000, 'root'),
            http('root', 0),
        ])

        expect(chain.root.offset).toBeUndefined()
        expect(chain.effects.map(row => row.offset)).toEqual(['+4 ms', '+14 ms', '+2.0 s'])
    })

    it('keeps the order of events with the same time stable, oldest of the list last', () => {
        const [chain] = buildTimeline([kafka('b', 5, 'root'), kafka('a', 5, 'root'), http('root', 0)])

        expect(ids(chain)).toEqual(['root', 'a', 'b'])
    })

    it('shows an effect as a root with a note when its cause is not kept', () => {
        const chains = buildTimeline([mqtt('orphan', 100, 'gone'), http('root', 0)])

        const orphan = chains.find(chain => chain.root.event.id === 'orphan')!
        expect(orphan.root.missingCause).toBe(true)
        expect(orphan.root.offset).toBeUndefined()
        expect(chains.find(chain => chain.root.event.id === 'root')!.root.missingCause).toBe(false)
    })

    it('keeps the effects of an orphan below it', () => {
        const [chain] = buildTimeline([http('child', 120, 'orphan'), mqtt('orphan', 100, 'gone')])

        expect(ids(chain)).toEqual(['orphan', 'child'])
        expect(chain.effects[0].offset).toBe('+20 ms')
    })

    it('leaves out log events', () => {
        const log = event('log', 1, { namespace: 'kafka', type: 'log', name: 'Shop' }, { level: 'info', message: 'x' })

        const chains = buildTimeline([log, http('root', 0)])

        expect(chains.map(chain => chain.root.event.id)).toEqual(['root'])
    })

    it('leaves out the messages of a stream, they belong to their request', () => {
        const message = event('m', 1, { namespace: 'http', type: 'stream-message', name: 'Chat' })

        expect(buildTimeline([message])).toEqual([])
    })

    it('does not offset an effect that happened before its root (clock skew)', () => {
        const [chain] = buildTimeline([kafka('kafka', -3, 'root'), http('root', 0)])

        expect(chain.effects[0].offset).toBe('+0 ms')
    })
})

describe('formatOffset', () => {
    it.each([
        [0, '+0 ms'],
        [4, '+4 ms'],
        [999, '+999 ms'],
        [1000, '+1.0 s'],
        [2040, '+2.0 s'],
        [2960, '+3.0 s'],
        [65000, '+65.0 s'],
    ])('%d ms is %s', (ms, expected) => {
        expect(formatOffset(ms)).toBe(expected)
    })
})

describe('rows', () => {
    function row(e: ServiceEvent) {
        return buildTimeline([e])[0].root
    }

    it('shows an HTTP request with its method, path and status', () => {
        expect(row(http('a', 0))).toMatchObject({
            protocol: 'http', label: 'HTTP', title: 'POST /orders', status: { text: '201', tone: 'success' }, service: 'Shop',
        })
    })

    it('tones the status of an HTTP response by its class', () => {
        const withStatus = (statusCode: number) => row(event('a', 0, { namespace: 'http', type: 'request', name: 'Shop', method: 'GET', path: '/' }, { request: {}, response: { statusCode } })).status
        expect(withStatus(302)?.tone).toBe('success')
        expect(withStatus(404)?.tone).toBe('warning')
        expect(withStatus(500)?.tone).toBe('error')
    })

    it('shows a request without a response as failed', () => {
        const failed = event('a', 0, { namespace: 'http', type: 'request', name: 'Shop', method: 'GET', path: '/' }, { request: {}, error: 'timeout' })

        expect(row(failed).status).toEqual({ text: 'Error', tone: 'error' })
    })

    it('shows a request of a script as an outgoing HTTP request with the script', () => {
        const client = event('a', 0, { namespace: 'http', type: 'client', name: 'orders.js', method: 'POST' }, {
            request: { method: 'POST', url: 'https://hooks.example/x' }, response: { statusCode: 200 },
        })

        expect(row(client)).toMatchObject({
            protocol: 'http', label: 'HTTP→', title: 'POST https://hooks.example/x', script: 'orders.js', service: undefined,
        })
    })

    it('shows a webhook call as an outgoing HTTP request with its script', () => {
        const webhook = event('a', 0, { namespace: 'http', type: 'request', name: 'Shop', method: 'POST', webhook: 'orderCreated' }, {
            request: { method: 'POST', url: 'https://hooks.example/y' }, response: { statusCode: 202 }, script: '/scripts/hooks.js',
        })

        expect(row(webhook)).toMatchObject({ label: 'HTTP→', title: 'POST https://hooks.example/y', script: '/scripts/hooks.js' })
    })

    it('shows the topic and the key of a Kafka message and its script', () => {
        expect(row(kafka('a', 0))).toMatchObject({
            protocol: 'kafka', label: 'Kafka', title: 'order.created key 4711', script: '/scripts/orders.js', status: undefined,
        })
    })

    it('shows a Kafka message without a key by its topic', () => {
        const noKey = event('a', 0, { namespace: 'kafka', type: 'message', name: 'Shop', topic: 't' }, { topic: 't', key: {} })

        expect(row(noKey).title).toBe('t')
        expect(row(noKey).script).toBeUndefined()
    })

    // a rejected message has its key only in `binary`
    it('shows a rejected Kafka message as an error', () => {
        const rejected = event('a', 0, { namespace: 'kafka', type: 'message', name: 'Shop', topic: 't' },
            { topic: 't', offset: -1, messageId: '', key: { value: '', binary: btoa('4711') }, error: 'unknown topic t' })

        expect(row(rejected)).toMatchObject({ title: 't key 4711', status: { text: 'Rejected', tone: 'error' } })
        expect(fullViewOf(rejected)).toEqual({ route: 'kafkaMessage', params: { id: 'a' } })
    })

    it('shows a Kafka request by its name', () => {
        const request = event('a', 0, { namespace: 'kafka', type: 'request', name: 'Shop' }, { header: { requestName: 'FindCoordinator' } })

        expect(row(request)).toMatchObject({ label: 'Kafka', title: 'FindCoordinator' })
    })

    it('shows an MQTT message by its topic and a rejected one as an error', () => {
        expect(row(mqtt('a', 0))).toMatchObject({ protocol: 'mqtt', label: 'MQTT', title: 'sensors/temp', script: 'bridge.js' })

        const rejected = event('b', 0, { namespace: 'mqtt', type: 'message', name: 'Sensors', topic: 't' }, { topic: 't', error: 'qos 2 exceeds binding' })
        expect(row(rejected).status).toEqual({ text: 'Rejected', tone: 'error' })
    })

    it('shows an MQTT request by its packet type', () => {
        const connect = event('a', 0, { namespace: 'mqtt', type: 'request', name: 'Sensors' }, { type: 1 })
        const unknown = event('b', 0, { namespace: 'mqtt', type: 'request', name: 'Sensors' }, { type: 99 })

        expect(row(connect).title).toBe('Connect')
        expect(row(unknown).title).toBe('unknown (99)')
    })

    it('shows a WebSocket message with its direction and channel', () => {
        const message = event('a', 0, { namespace: 'websocket', type: 'message', name: 'Chat', channel: '/chat' }, {
            channel: '/chat', direction: 'send', script: 'chat.js',
        })

        expect(row(message)).toMatchObject({ protocol: 'websocket', label: 'WebSocket', title: 'send /chat', script: 'chat.js' })
    })

    it('shows a WebSocket connection by what happened', () => {
        const connect = event('a', 0, { namespace: 'websocket', type: 'connection', name: 'Chat', channel: '/chat' }, { type: 'connect', channel: '/chat' })

        expect(row(connect).title).toBe('connect /chat')
    })

    it('shows an LDAP request by its operation and what it is about', () => {
        const search = event('a', 0, { namespace: 'ldap', name: 'Dir', operation: 'search' }, {
            request: { operation: 'Search', filter: '(uid=alice)' }, response: { status: 'Success' }, duration: 2,
        })
        const failed = event('b', 0, { namespace: 'ldap', name: 'Dir', operation: 'bind' }, {
            request: { operation: 'Bind', name: 'cn=admin' }, response: { status: 'InvalidCredentials' }, duration: 2,
        })
        const unbind = event('c', 0, { namespace: 'ldap', name: 'Dir', operation: 'unbind' }, { request: { operation: 'Unbind' }, duration: 0 })

        expect(row(search)).toMatchObject({ protocol: 'ldap', label: 'LDAP', title: 'Search (uid=alice)', status: { text: 'Success', tone: 'success' } })
        expect(row(failed).status).toEqual({ text: 'InvalidCredentials', tone: 'error' })
        expect(row(unbind)).toMatchObject({ title: 'Unbind', status: undefined })
    })

    it('shows a mail by its subject and a rejected one as an error', () => {
        const mail = event('a', 0, { namespace: 'mail', name: 'Mailserver' }, { from: 'a@b.c', to: ['d@e.f'], subject: 'Welcome', error: '' })
        const rejected = event('b', 0, { namespace: 'mail', name: 'Mailserver' }, { from: 'a@b.c', to: [], subject: '', error: 'no such user' })

        expect(row(mail)).toMatchObject({ protocol: 'mail', label: 'Mail', title: 'Welcome', status: { text: 'Accepted', tone: 'success' } })
        expect(row(rejected)).toMatchObject({ title: 'a@b.c', status: { text: 'Rejected', tone: 'error' } })
    })

    it('shows a job run by its name, schedule and status', () => {
        const job = event('a', 0, { namespace: 'job', name: 'tick' }, {
            schedule: '5s', duration: 3, tags: { name: 'tick' }, logs: [{ level: 'warn', message: 'slow' }],
        })

        expect(row(job)).toMatchObject({
            protocol: 'job', label: 'Job', title: 'tick (every 5s)', status: { text: 'Warning', tone: 'warning' }, service: undefined,
        })
    })

    it('shows the schedule of a job as it is when it is not an interval', () => {
        const cron = event('a', 0, { namespace: 'job', name: 'nightly' }, { schedule: '0 0 * * *', tags: { name: 'nightly' }, logs: null })

        expect(row(cron).title).toBe('nightly (0 0 * * *)')
    })

    it('treats an event of another namespace as no protocol of the timeline', () => {
        expect(eventProtocol(event('a', 0, { namespace: 'other' }))).toBeUndefined()
        expect(buildTimeline([event('a', 0, { namespace: 'other' })])).toEqual([])
    })
})

describe('filterChains', () => {
    const chains = buildTimeline([
        kafka('kafka', 4, 'root'),
        http('root', 0),
        mqtt('lonely', 100),
        event('job', 200, { namespace: 'job', name: 'tick' }, { schedule: '5s', tags: { name: 'tick' }, logs: null }),
    ])

    it('keeps all chains without a filter', () => {
        expect(filterChains(chains, { onlyChains: false, protocols: [] })).toHaveLength(3)
    })

    it('hides roots without effects with Only chains', () => {
        const filtered = filterChains(chains, { onlyChains: true, protocols: [] })

        expect(filtered.map(chain => chain.root.event.id)).toEqual(['root'])
    })

    it('filters the roots by protocol, not their effects', () => {
        const filtered = filterChains(chains, { onlyChains: false, protocols: ['http', 'job'] })

        expect(filtered.map(chain => chain.root.event.id)).toEqual(['job', 'root'])
        expect(filtered[1].effects).toHaveLength(1)
    })

    it('combines both filters', () => {
        expect(filterChains(chains, { onlyChains: true, protocols: ['job'] })).toEqual([])
    })
})

describe('pageOfChains', () => {
    const chains = buildTimeline(Array.from({ length: 5 }, (_, i) => http(`e${i}`, i * 1000)))

    it('slices the roots of a page', () => {
        expect(pageOfChains(chains, 1, 2).map(chain => chain.root.event.id)).toEqual(['e4', 'e3'])
        expect(pageOfChains(chains, 3, 2).map(chain => chain.root.event.id)).toEqual(['e0'])
    })

    it('has no rows beyond the last page', () => {
        expect(pageOfChains(chains, 4, 2)).toEqual([])
    })
})

describe('panelKind', () => {
    it.each([
        [{ namespace: 'http', type: 'request' }, 'http'],
        [{ namespace: 'http', type: 'client' }, 'http'],
        [{ namespace: 'kafka', type: 'message' }, 'kafka-message'],
        [{ namespace: 'kafka', type: 'request' }, 'kafka-request'],
        [{ namespace: 'mqtt', type: 'message' }, 'mqtt-message'],
        [{ namespace: 'mqtt', type: 'request' }, 'mqtt-request'],
        [{ namespace: 'websocket', type: 'message' }, 'websocket-message'],
        [{ namespace: 'websocket', type: 'connection' }, 'websocket-event'],
        [{ namespace: 'ldap' }, 'ldap'],
        [{ namespace: 'mail' }, 'mail'],
        [{ namespace: 'job' }, 'job'],
    ])('%j opens the panel %s', (traits, kind) => {
        expect(panelKind(event('a', 0, traits as Traits))).toBe(kind)
    })
})

describe('timelineProtocols', () => {
    it('names the protocols of the filter, Jobs for the job namespace', () => {
        expect(timelineProtocols.map(p => p.label)).toEqual(['HTTP', 'Kafka', 'MQTT', 'WebSocket', 'LDAP', 'Mail', 'Jobs'])
        expect(timelineProtocols.find(p => p.id === 'job')?.label).toBe('Jobs')
    })
})

describe('fullViewOf', () => {
    it('names the full view of an event of each protocol', () => {
        expect(fullViewOf(http('a', 0))).toEqual({ route: 'httpRequest', params: { id: 'a' } })
        expect(fullViewOf(kafka('k', 0))).toEqual({ route: 'kafkaMessage', params: { id: 'k' } })
        expect(fullViewOf(mqtt('m', 0))).toEqual({ route: 'mqttMessage', params: { id: 'm' } })
        expect(fullViewOf(event('r', 0, { namespace: 'kafka', type: 'request', name: 'Shop' })))
            .toEqual({ route: 'kafkaRequest', params: { service: 'Shop', id: 'r' } })
        expect(fullViewOf(event('r', 0, { namespace: 'mqtt', type: 'request', name: 'Sensors' })))
            .toEqual({ route: 'mqttRequest', params: { service: 'Sensors', id: 'r' } })
        expect(fullViewOf(event('w', 0, { namespace: 'websocket', type: 'message', name: 'Chat' })))
            .toEqual({ route: 'websocketMessage', params: { id: 'w' } })
        expect(fullViewOf(event('c', 0, { namespace: 'websocket', type: 'connection', name: 'Chat' })))
            .toEqual({ route: 'websocketEvent', params: { service: 'Chat', id: 'c' } })
        expect(fullViewOf(event('l', 0, { namespace: 'ldap', name: 'Dir' }))).toEqual({ route: 'ldapRequest', params: { id: 'l' } })
        expect(fullViewOf(event('j', 0, { namespace: 'job', name: 'tick' }))).toEqual({ route: 'job', params: { id: 'j' } })
    })

    it('opens a mail by its message id and has none for a rejected mail', () => {
        const traits = { namespace: 'mail', name: 'Mailserver' }

        expect(fullViewOf(event('a', 0, traits, { messageId: 'm1', error: '' }))).toEqual({ route: 'smtpMail', params: { id: 'm1' } })
        expect(fullViewOf(event('b', 0, traits, { messageId: '', error: 'no such user' }))).toBeUndefined()
    })
})

describe('formatTime', () => {
    it('shows the date and the time to the millisecond', () => {
        expect(formatTime('2026-02-14T10:00:00.120+00:00')).toMatch(/^2026-02-1\d \d\d:\d\d:00\.120$/)
    })
})

describe('scriptLabel', () => {
    it('names a playground script by its URL, as config and as event of a script request', () => {
        const playground = { id: 'p1', url: 'playground:///orders.ts' } as Config

        expect(scriptLabel('p1', [playground])).toBe('playground:/orders.ts')
        expect(scriptLabel('playground:///orders.ts', [])).toBe('playground:/orders.ts')
    })


    const configs = [{ id: '66313031', url: 'file:///mocks/orders.js?x=1' }] as Config[]

    it('shows the file name of the config that the id of an event names', () => {
        expect(scriptLabel('66313031', configs)).toBe('orders.js')
    })

    it('shows the file name of a path or the name as it is while the configs are not known', () => {
        expect(scriptLabel('/scripts/orders.js', [])).toBe('orders.js')
        expect(scriptLabel('orders.js', configs)).toBe('orders.js')
    })

    it('shows nothing for an event without a script', () => {
        expect(scriptLabel(undefined, configs)).toBeUndefined()
    })
})
