import { app } from 'mokapi'

// The playground endpoints answer like the real API but keep no state: GET lists the scripts below,
// PUT echoes the source as a running script of the next run and DELETE answers 204.
// The scripts are sorted by name, as the real list is. They cover what the views show: running with
// handled requests (orders.ts), running without output, failed with and without a line, a run that is
// not loaded yet, a long name and many scripts. A script that is changed or stopped in the browser is
// a draft in the localStorage that differs from, or is missing in, this list.
export default function () {
    app.http()
        .operation('getPlaygroundScripts', (_, res) => {
            res.data = scripts
        })
        .operation('runPlaygroundScript', (req, res) => {
            res.data = { name: req.path['name'], source: req.body.source, status: 'running', run: script.run + 1 }
        })
        .operation('stopPlaygroundScript', (_, res) => {
            res.rebuild(204)
        })
        .operation('getPlaygroundOutput', (req, res) => {
            const output = outputOf(req.path['name'], req.query['since'] ? parseInt(req.query['since']) : 0)
            if (!output) {
                res.rebuild(404)
                return
            }
            res.data = output
        })
}

const loadedAt = '2024-12-01T10:00:00Z'

interface MockScript {
    name: string
    source: string
    status: 'running' | 'error'
    run: number
    loaded?: string
    error?: { message: string, line?: number, column?: number }
}

export const script: MockScript = {
    name: 'orders.ts',
    source: `import { on } from 'mokapi'

export default function () {
    on('http', (request, response) => {
        console.log('order requested')
        response.statusCode = 201
    })
}
`,
    status: 'running',
    run: 1,
    loaded: loadedAt
}

export interface MockLine {
    seq: number
    run: number
    time: string
    level: string
    kind?: 'loaded' | 'failed' | 'handled'
    message: string
    eventId?: string
}

// The lines are what Mokapi writes: `loaded` has the level log and the message `<name> loaded`, `handled` has the level log and
// no message. Line 3 belongs to a request of the Petstore in http.ts. Line 4 says that a handler was called for another request
// without logging anything. It is a minute later, so line 3 is old enough to say its event is gone if Mokapi doesn't have it.
export const lines: MockLine[] = [
    { seq: 1, run: 1, time: '2024-12-01T10:00:00Z', level: 'log', kind: 'loaded', message: 'orders.ts loaded' },
    { seq: 2, run: 1, time: '2024-12-01T10:00:05Z', level: 'warn', message: 'no order id in the request' },
    { seq: 3, run: 1, time: '2024-12-01T10:00:10Z', level: 'info', message: 'order requested', eventId: '9e058601-562a-4063-a3b2-066ba624893a' },
    { seq: 4, run: 1, time: '2024-12-01T10:01:10Z', level: 'log', kind: 'handled', message: '', eventId: 'a5409fc1-6a5a-4c0b-be39-a6b80885e41b' }
]

// The run number counts the runs of all scripts, the seq the lines of all scripts.
let runs = script.run
let lastSeq = lines[lines.length - 1].seq

function started(name: string, source: string, loaded?: string): MockScript {
    return { name, source, status: 'running', run: ++runs, ...(loaded ? { loaded } : {}) }
}

function failed(name: string, source: string, error: MockScript['error']): MockScript {
    return { name, source, status: 'error', run: ++runs, loaded: loadedAt, error }
}

const quiet = (name: string) => `// ${name} does nothing yet\nexport default function () {}\n`

const brokenSource = 'const a = 1\nconst = 2\n'
const importSource = "import axios from 'axios'\n\nexport default function () {}\n"

// payments.ts ran three times: the first run ended with a newer version, the second failed, the third is the current one
const paymentsRuns = [++runs, ++runs]
const payments = started('payments.ts', quiet('payments.ts'), loadedAt)
const pricing = failed('pricing.js', brokenSource, { message: 'SyntaxError: Unexpected token =', line: 2, column: 7 })
const reports = failed('reports.js', importSource, {
    message: "playground scripts can only import Mokapi modules (mokapi, mokapi/faker, mokapi/mustache): 'axios' is not supported"
})
const sensors = Array.from({ length: 16 }, (_, i) => {
    const name = `sensor-${String(i + 1).padStart(2, '0')}.js`
    return started(name, quiet(name), loadedAt)
})
const sensorHub = started('sensors.js', quiet('sensors.js'), loadedAt)
const longNameFile = 'shipping-notifications-for-the-european-warehouses-and-returns-desk.ts'
const longName = started(longNameFile, quiet(longNameFile), loadedAt)
const ticker = started('ticker.js', quiet('ticker.js'), loadedAt)
// started, but the engine has not reported the result yet
const warmup = started('warmup.js', quiet('warmup.js'))

// sorted by name like the list of the real API
export const scripts: MockScript[] = [script, payments, pricing, reports, ...sensors, sensorHub, longName, ticker, warmup]

// What Mokapi writes itself when a run ends: `<name> loaded`, or the error. Nothing while it is still loading.
function loadLines(s: MockScript): MockLine[] {
    if (s.error) {
        return [{ seq: ++lastSeq, run: s.run, time: loadedAt, level: 'error', kind: 'failed', message: s.error.message }]
    }
    return s.loaded ? [{ seq: ++lastSeq, run: s.run, time: loadedAt, level: 'log', kind: 'loaded', message: `${s.name} loaded` }] : []
}

// The events the output of payments.ts links to. All exist in the events of the other mocks (http.ts, kafka.ts, jobs.ts) except
// the two of a request that has to be loaded: `gone` is old enough to be gone for good, `later` is the newest entry and not
// there yet, a test answers it through page.route.
export const eventIds = {
    // GET /pet/{petId}, called with a query
    requestWithQuery: '5a1d0000-0000-4000-8000-000000000001',
    requestPost: 'ac509b4f-9254-4bb7-abbb-90c100310ad7',
    requestParallel: 'a5348a42-b69d-409f-8698-044d2ba845a3',
    // a handler that logged nothing
    silentRequest: 'a5409fc1-6a5a-4c0b-be39-a6b80885e41b',
    message: '5d549ffe-97cd-477d-8db6-27ed4963c08d',
    silentMessage: '670ce171-808c-4f8e-a7cd-209b008aada5',
    jobRun: '7001',
    failedJobRun: '7002',
    lateJobRun: '7004',
    // a URL of 240 characters without a break
    longUrl: '5a1d0000-0000-4000-8000-000000000002',
    gone: '5a1d0000-0000-4000-8000-0000000000aa',
    later: '5a1d0000-0000-4000-8000-0000000000bb',
}

const at = (time: string) => `2024-12-01T${time}Z`

// The output of payments.ts, oldest line first, to be compared with its entries (newest first): run 1 logs before it is loaded,
// handles a request with a query, a message, a silent request and a job run that ends after run 2 failed. Run 3 handles a request
// that logs 28 lines with an error as the 20th, parallel to a second request, a silent message, two job runs, a request whose
// event is gone and one that is not there yet.
function paymentsOutput(): MockLine[] {
    const [first, second] = paymentsRuns
    const third = payments.run
    const log = (run: number, time: string, level: string, message: string, eventId?: string, kind?: MockLine['kind']): MockLine =>
        ({ seq: ++lastSeq, run, time: at(time), level, ...(kind ? { kind } : {}), message, ...(eventId ? { eventId } : {}) })
    const post = (i: number) => log(third, `10:00:${10 + Math.floor(i / 2)}`, i === 19 ? 'error' : i === 7 ? 'warn' : 'log',
        i === 19 ? 'payment declined: card expired' : `step ${i + 1} of the payment`, eventIds.requestPost)
    const postLines = (from: number, to: number) => Array.from({ length: to - from }, (_, i) => post(from + i))
    const parallel = () => [log(third, '10:00:12', 'info', 'stock checked', eventIds.requestParallel), log(third, '10:00:13', 'info', 'stock reserved', eventIds.requestParallel)]

    return [
        log(first, '09:58:00', 'log', 'connecting to the ledger'),
        log(first, '09:58:00', 'log', 'payments.ts loaded', undefined, 'loaded'),
        log(first, '09:58:10', 'info', 'charge for pet 42', eventIds.requestWithQuery),
        log(first, '09:58:10', 'log', 'ledger answered in 12 ms', eventIds.requestWithQuery),
        log(first, '09:58:20', 'info', 'stock changed', eventIds.message),
        log(first, '09:58:30', 'log', '', eventIds.silentRequest, 'handled'),
        log(second, '09:59:00', 'log', 'connecting to the ledger'),
        log(second, '09:59:00', 'error', 'ReferenceError: ledger is not defined', undefined, 'failed'),
        log(first, '09:59:20', 'info', 'cleanup started', eventIds.lateJobRun),
        log(third, '10:00:00', 'log', 'payments.ts loaded', undefined, 'loaded'),
        log(third, '10:00:05', 'log', '', eventIds.silentMessage, 'handled'),
        ...postLines(0, 3), ...parallel(), ...postLines(3, 28),
        log(third, '10:00:40', 'info', 'sync started', eventIds.jobRun),
        log(third, '10:00:41', 'debug', 'fetched 12 items', eventIds.jobRun),
        log(third, '10:00:50', 'error', 'connection refused', eventIds.failedJobRun),
        log(third, '10:00:55', 'info', 'label printed', eventIds.longUrl),
        log(third, '10:01:00', 'info', 'order archived', eventIds.gone),
        log(third, '10:02:20', 'info', 'refund queued', eventIds.later),
    ]
}

// ticker.js adds a request with each poll, so a live update can be seen without state in the mock: the answer depends on `since`
// alone. Its first answer is the load with seven lines of its own, so that the entry is cut, and the first six requests: seq 1001 is
// `loaded`, 1002 to 1008 are logged outside of a handler. Every other seq is the request with the number seq - 1008.
const tickBase = 1000
const tickWarmup = 8
const tickFirstRequests = 6
const tickRequests = 29
const tickEventId = (n: number) => `71c40000-0000-4000-8000-${String(n).padStart(12, '0')}`
const tickTime = (k: number) => at(`11:00:${String(k).padStart(2, '0')}`)
const tick = (k: number): MockLine => k === 1
    ? { seq: tickBase + 1, run: ticker.run, time: tickTime(k), level: 'log', kind: 'loaded', message: 'ticker.js loaded' }
    : k <= tickWarmup
        ? { seq: tickBase + k, run: ticker.run, time: tickTime(k), level: 'log', message: `warming up, step ${k - 1}` }
        : { seq: tickBase + k, run: ticker.run, time: tickTime(k), level: 'info', message: `request ${k - tickWarmup}`, eventId: tickEventId(k - tickWarmup - 1) }

const staticLines = new Map(scripts.slice(1).filter(s => s !== ticker).map(s => [s.name, s === payments ? paymentsOutput() : loadLines(s)]))

// The events that are only reachable by their id, so the lists of requests don't change.
export const events = [
    {
        id: eventIds.requestWithQuery,
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' },
        time: '2024-12-01T09:58:10Z',
        data: {
            request: { method: 'GET', url: 'http://127.0.0.1:18080/pet/42?verbose=true', contentType: 'application/json' },
            response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, body: '{"id":42}' },
            duration: 14,
            actions: [],
            clientIP: '127.0.0.1'
        }
    },
    {
        id: eventIds.longUrl,
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' },
        time: at('10:00:55'),
        data: {
            request: { method: 'GET', url: `http://127.0.0.1:18080/pet/${'x'.repeat(240)}?verbose=true`, contentType: 'application/json' },
            response: { statusCode: 404, headers: { 'Content-Type': 'application/json' }, body: '{}' },
            duration: 3,
            actions: [],
            clientIP: '127.0.0.1'
        }
    },
    ...Array.from({ length: tickRequests }, (_, n) => ({
        id: tickEventId(n),
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET' },
        time: tickTime(n + tickWarmup + 1),
        data: {
            request: { method: 'GET', url: `http://127.0.0.1:18080/pet/${n + 1}`, contentType: 'application/json' },
            response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, body: `{"id":${n + 1}}` },
            duration: 5,
            actions: [],
            clientIP: '127.0.0.1'
        }
    }))
]

// The answer of GET /api/playground/scripts/{name}/output, undefined for a script that doesn't run.
// `next` is the seq of the newest line of all scripts, like the real API. The one of ticker.js is its own.
export function outputOf(name: string, since: number) {
    if (name === ticker.name) {
        const k = Math.max(since - tickBase, 0) + 1
        if (k > tickWarmup + tickRequests) {
            return { lines: [], next: since }
        }
        const last = k === 1 ? tickWarmup + tickFirstRequests : k
        return { lines: Array.from({ length: last - k + 1 }, (_, i) => tick(k + i)), next: tickBase + last }
    }
    const all = name === script.name ? lines : staticLines.get(name)
    if (!all) {
        return undefined
    }
    return { lines: all.filter(x => x.seq > since), next: lastSeq }
}
