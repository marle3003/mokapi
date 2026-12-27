import { app } from 'mokapi'
import { get } from 'mokapi/http'

export default function() {
    // get() waits for /awaits, which this script answers with a handler that uses await
    app.http().get('/via-await', (req, res) => {
        try {
            res.data = { awaits: get('http://127.0.0.1:__HTTP__/awaits', { timeout: '5s' }).json() }
        } catch (e) {
            res.data = { error: String(e) }
        }
    })

    app.http().get('/awaits', async (req, res) => {
        await Promise.resolve()
        res.data = { name: 'awaits' }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-await', (req, res) => {
        res.body = 'ready'
    })
}
