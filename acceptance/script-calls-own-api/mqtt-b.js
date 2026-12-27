import { app } from 'mokapi'

export default function() {
    app.mqtt().topic('chain/b').message((message) => {
        app.mqtt().publish('chain/c', { data: 'from b' })
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-mqtt-b', (req, res) => {
        res.body = 'ready'
    })
}
