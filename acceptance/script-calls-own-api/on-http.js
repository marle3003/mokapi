import { app, on } from 'mokapi'
import { get } from 'mokapi/http'

export default function() {
    // on('http') runs for every request, so it also runs for the one that get() sends
    on('http', () => {})

    // another script answers this path, this script has no handler for it
    app.http().get('/via-on-http', (req, res) => {
        const answer = get('http://127.0.0.1:__HTTP__/answered-by-other-script', { timeout: '5s' })
        res.data = { answer: answer.json() }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-on-http', (req, res) => {
        res.body = 'ready'
    })
}
