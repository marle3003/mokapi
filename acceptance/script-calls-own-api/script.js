import { app } from 'mokapi'
import { get } from 'mokapi/http'

export default function() {
    // reads another path of this API, which this script handles too
    app.http().get('/outer', (req, res) => {
        const inner = get('http://127.0.0.1:__HTTP__/inner', { timeout: '3s' })
        res.data = { inner: inner.json() }
    })

    app.http().get('/inner', (req, res) => {
        res.data = { name: 'inner' }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
