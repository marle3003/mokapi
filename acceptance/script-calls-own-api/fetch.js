import { app } from 'mokapi'
import { fetch } from 'mokapi/http'

export default function() {
    app.http().get('/via-fetch', async (req, res) => {
        const inner = await fetch('http://127.0.0.1:__HTTP__/fetch-inner', { timeout: '5s' })
        res.data = { inner: inner.json() }
    })

    app.http().get('/fetch-inner', (req, res) => {
        res.data = { name: 'fetch-inner' }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-fetch', (req, res) => {
        res.body = 'ready'
    })
}
