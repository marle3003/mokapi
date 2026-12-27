import { app } from 'mokapi'

export default function() {
    // the request starts the chain: a -> script A -> b -> script B -> c -> script A -> d
    app.http().post('/kafka/start', (req, res) => {
        app.kafka().produce('a', { key: 'chain', data: 'start' })
        res.statusCode = 204
    })

    app.kafka().topic('a').message((message) => {
        app.kafka().produce('b', { key: 'chain', data: 'from a' })
    })

    app.kafka().topic('c').message((message) => {
        app.kafka().produce('d', { key: 'chain', data: 'seen by a' })
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-kafka-a', (req, res) => {
        res.body = 'ready'
    })
}
