import { app } from 'mokapi'

export default function() {
    app.kafka().topic('b').message((message) => {
        app.kafka().produce('c', { key: 'chain', data: 'from b' })
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-kafka-b', (req, res) => {
        res.body = 'ready'
    })
}
