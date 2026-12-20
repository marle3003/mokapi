import { app, delay } from 'mokapi'

export default function() {
    app.api('Chat API').http().post('/chat/completions', async (req, res) => {
        const stream = res.stream()
        for (const word of ['Hello', ' world']) {
            stream.send({ event: 'chunk', data: word })
            await delay(100)
        }
        stream.send({ event: 'done', data: '[DONE]' })
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
