import { app } from 'mokapi'

// The playground endpoints answer like the real API but keep no state: one script `orders.ts` is
// running, PUT echoes the source as a running script and DELETE answers 204.
export default function () {
    app.http()
        .operation('getPlaygroundScripts', (_, res) => {
            res.data = [script]
        })
        .operation('runPlaygroundScript', (req, res) => {
            res.data = { name: req.path['name'], source: req.body.source, status: 'running' }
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
    status: 'running'
}

// the last line belongs to a request of the Petstore in http.ts
export const lines = [
    { seq: 1, time: '2024-12-01T10:00:00Z', level: 'info', message: 'script loaded' },
    { seq: 2, time: '2024-12-01T10:00:05Z', level: 'warn', message: 'no order id in the request' },
    { seq: 3, time: '2024-12-01T10:00:10Z', level: 'info', message: 'order requested', eventId: '9e058601-562a-4063-a3b2-066ba624893a' }
]
