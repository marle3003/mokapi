// The MQTT scripting page (docs/mqtt/scripting.md) shows this script.
import { app, every } from 'mokapi'

export default function() {
    // An HTTP request publishes an MQTT message
    app.http().post('/motion', (req, res) => {
        app.mqtt().publish('sensors/motion', { data: req.body })
        res.statusCode = 204
    })

    // A job publishes a generated reading every 10 seconds
    every('10s', () => {
        app.mqtt().publish('sensors/humidity', {})
    })

    // A handler changes messages before they are delivered
    app.mqtt().topic('sensors/pressure').message((message) => {
        const reading = JSON.parse(message.value)
        reading.value = Math.round(reading.value * 10) / 10
        reading.unit = 'hPa'
        message.value = JSON.stringify(reading)
    })

    // A handler publishes an alert on another topic. topic('sensors/temperature') limits it
    // to this topic, app.mqtt().message() would also run for the alert itself
    app.mqtt().topic('sensors/temperature').message((message) => {
        const reading = JSON.parse(message.value)
        if (reading.value > 30) {
            const alert = { sensorId: reading.sensorId, value: reading.value, text: 'Too hot' }
            console.log(`Alert: ${JSON.stringify(alert)}`)
            app.mqtt().publish('sensors/alerts', { data: alert })
        }
    })

    // New subscribers get the retained status. An empty retained value removes it
    app.mqtt().publish('devices/status', { data: { state: 'online' }, retain: true })
    app.http().delete('/devices/status', (req, res) => {
        app.mqtt().publish('devices/status', { value: '', retain: true })
        res.statusCode = 204
    })

    // value is published as written, without validation against the AsyncAPI schema
    app.http().post('/sensors/battery/invalid', (req, res) => {
        app.mqtt().publish('sensors/battery', { value: '{"sensorId": "b1", "level": "low"}' })
        res.statusCode = 204
    })

    // Test-only, not part of the page: answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
