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

// line 3 belongs to a request of the Petstore in http.ts. Line 4 says that a handler was called for
// another request without logging anything, the output doesn't show it.
export const lines = [
    { seq: 1, run: 1, time: '2024-12-01T10:00:00Z', level: 'info', kind: 'loaded', message: 'script loaded' },
    { seq: 2, run: 1, time: '2024-12-01T10:00:05Z', level: 'warn', message: 'no order id in the request' },
    { seq: 3, run: 1, time: '2024-12-01T10:00:10Z', level: 'info', message: 'order requested', eventId: '9e058601-562a-4063-a3b2-066ba624893a' },
    { seq: 4, run: 1, time: '2024-12-01T10:00:15Z', level: 'log', kind: 'handled', message: '', eventId: '0f4c2d7a-6a7c-4e0e-9a54-3f1c1d2b8a11' }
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
// started, but the engine has not reported the result yet
const warmup = started('warmup.js', quiet('warmup.js'))

// sorted by name like the list of the real API
export const scripts: MockScript[] = [script, payments, pricing, reports, ...sensors, sensorHub, longName, warmup]

// What Mokapi writes itself when a run ends: `<name> loaded`, or the error. Nothing while it is still loading.
function loadLines(s: MockScript) {
    if (s.error) {
        return [{ seq: ++lastSeq, run: s.run, time: loadedAt, level: 'error', kind: 'failed', message: s.error.message }]
    }
    return s.loaded ? [{ seq: ++lastSeq, run: s.run, time: loadedAt, level: 'info', kind: 'loaded', message: `${s.name} loaded` }] : []
}

// the lines of the scripts other than orders.ts
const otherLines = new Map(scripts.slice(1).map(s => [s.name, loadLines(s)]))

// The answer of GET /api/playground/scripts/{name}/output, undefined for a script that doesn't run.
// `next` is the seq of the newest line of all scripts, like the real API.
export function outputOf(name: string, since: number) {
    const all = name === script.name ? lines : otherLines.get(name)
    if (!all) {
        return undefined
    }
    return { lines: all.filter(x => x.seq > since), next: lastSeq }
}
