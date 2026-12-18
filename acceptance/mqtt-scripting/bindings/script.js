import { app, on } from 'mokapi'
import { publish } from 'mokapi/mqtt'

export default function () {
    // Test-only: the request body is the argument of mqtt.publish(), so a test chooses
    // which arguments the script sets and which ones the bindings have to provide
    app.http().post('/sim/mqtt', (req, res) => {
        try {
            publish(req.body)
            res.statusCode = 204
        } catch (e) {
            res.statusCode = 422
            res.body = String(e)
        }
    })

    // Request/reply: the handler reads qos and the properties of the request and
    // changes the properties the subscriber gets
    on('mqtt', (msg) => {
        if (msg.topic !== 'home/request') {
            return
        }
        msg.correlationData = `${msg.correlationData}|qos${msg.qos}`
        msg.responseTopic = `${msg.responseTopic}/handled`
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
