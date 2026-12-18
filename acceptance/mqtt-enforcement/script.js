import { app, on } from 'mokapi'

export default function () {
    // Test-only: the request body is the topic and the options of app.mqtt().publish()
    app.http().post('/sim/mqtt', (req, res) => {
        try {
            const { topic, ...options } = req.body
            app.mqtt().publish(topic, options)
            res.statusCode = 204
        } catch (e) {
            res.statusCode = 422
            res.body = String(e)
        }
    })

    // Test-only: remembers the topics the handler ran for
    const handled = new Set()
    app.http().get('/sim/handled', (req, res) => {
        res.body = String(handled.has(req.query.topic))
    })

    on('mqtt', (msg) => {
        handled.add(msg.topic)
        // The operation of this topic has retain: false. What a handler changes is not checked
        // against the bindings again.
        if (msg.topic.startsWith('home/handler-')) {
            msg.retain = true
        }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
