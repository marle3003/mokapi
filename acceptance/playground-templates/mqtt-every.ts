import { app, every } from 'mokapi'

export default function() {
    // Publishes a message to sensors/humidity of Sensor Service every 10 seconds.
    every('10s', () => {
        // Without data, Mokapi generates a message that is valid for the topic.
        app.api('Sensor Service').mqtt().publish('sensors/humidity', {})
    })
}
