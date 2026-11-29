import { app } from 'mokapi'

export default function() {
    // produces to the topic and partition it is running for. The reply is skipped, because
    // the handler runs for it as well.
    app.kafka().topic('loop').message((message) => {
        if (message.key === 'reply') {
            return
        }
        app.kafka().produce('loop', { key: 'reply', data: { x: 1 } })
    })
    app.http().get('/ping', (req, res) => { res.body = 'pong' })
}
