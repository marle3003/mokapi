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

    const http = app.api('Chat API').http()

    // the notification feed of a user: stays open after the handler returned
    http.get('/users/{userId}/events', (req, res) => {
        res.stream({ keepOpen: true }).send({ event: 'hello', data: req.path.userId })
    })

    // pushes the order to the feed of that user and answers with the number of feeds reached
    http.post('/users/{userId}/orders', (req, res) => {
        const notified = http.send(`/users/${req.path.userId}/events`, { event: 'order.created', data: '42' })
        res.data = { notified }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
