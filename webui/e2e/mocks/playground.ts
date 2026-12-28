import { app } from 'mokapi'

// The playground endpoints answer like the real API but keep no state: one script `orders.ts` is
// running, PUT echoes the source as a running script of the next run and DELETE answers 204.
export default function () {
    app.http()
        .operation('getPlaygroundScripts', (_, res) => {
            res.data = [script]
        })
        .operation('runPlaygroundScript', (req, res) => {
            res.data = { name: req.path['name'], source: req.body.source, status: 'running', run: script.run + 1 }
        })
        .operation('stopPlaygroundScript', (_, res) => {
            res.rebuild(204)
        })
        .operation('getPlaygroundOutput', (req, res) => {
            const since = req.query['since'] ? parseInt(req.query['since']) : 0
            res.data = { lines: lines.filter(x => x.seq > since), next: lines[lines.length - 1].seq }
        })
}

export const script = {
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
    loaded: '2024-12-01T10:00:00Z'
}

// line 3 belongs to a request of the Petstore in http.ts. Line 4 says that a handler was called for
// another request without logging anything, the output doesn't show it.
export const lines = [
    { seq: 1, run: 1, time: '2024-12-01T10:00:00Z', level: 'info', kind: 'loaded', message: 'script loaded' },
    { seq: 2, run: 1, time: '2024-12-01T10:00:05Z', level: 'warn', message: 'no order id in the request' },
    { seq: 3, run: 1, time: '2024-12-01T10:00:10Z', level: 'info', message: 'order requested', eventId: '9e058601-562a-4063-a3b2-066ba624893a' },
    { seq: 4, run: 1, time: '2024-12-01T10:00:15Z', level: 'log', kind: 'handled', message: '', eventId: '0f4c2d7a-6a7c-4e0e-9a54-3f1c1d2b8a11' }
]
