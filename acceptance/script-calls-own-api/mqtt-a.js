import { app } from 'mokapi'

export default function() {
    // the request starts the chain: chain/a -> script A -> chain/b -> script B -> chain/c -> script A -> chain/d
    app.http().post('/mqtt/start', (req, res) => {
        app.mqtt().publish('chain/a', { data: 'start' })
        res.statusCode = 204
    })

    app.mqtt().topic('chain/a').message((message) => {
        app.mqtt().publish('chain/b', { data: 'from a' })
    })

    app.mqtt().topic('chain/c').message((message) => {
        app.mqtt().publish('chain/d', { data: 'seen by a' })
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-mqtt-a', (req, res) => {
        res.body = 'ready'
    })
}
