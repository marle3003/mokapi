// The Kafka scripting page (docs/kafka/scripting.md) shows this script.
import { app, every } from 'mokapi'

export default function() {
    // An HTTP request produces a Kafka message
    app.http().post('/orders', (req, res) => {
        const order = req.body
        app.kafka().produce('orders', { key: String(order.id), data: order })
        res.statusCode = 204
    })

    // A job produces a message every 10 seconds
    every('10s', () => {
        app.kafka().produce('stock-levels', {
            data: { product: 'keyboard', quantity: Math.floor(Math.random() * 100) }
        })
    })

    // A handler changes messages before they are stored
    app.kafka().topic('payments').message((message) => {
        const payment = JSON.parse(message.value)
        payment.currency = payment.currency.toUpperCase()
        message.value = JSON.stringify(payment)
        message.headers = { ...message.headers, correlationId: message.key }
    })

    // A handler replies on another topic. topic('order-placed') limits it to this topic,
    // app.kafka().message() would also run for the reply on 'order-confirmed'
    app.kafka().topic('order-placed').message((message) => {
        const placed = JSON.parse(message.value)
        app.kafka().produce('order-confirmed', {
            key: message.key,
            data: { orderId: placed.orderId, status: 'confirmed' }
        })
    })

    // value is stored as written, without validation against the AsyncAPI schema
    app.http().post('/orders/invalid', (req, res) => {
        app.kafka().produce('orders', { key: 'broken', value: '{"id": "not-a-number"}' })
        res.statusCode = 204
    })

    // Test-only, not part of the page: produces after a timer, the request has long been answered
    app.http().post('/orders/later', (req, res) => {
        const order = req.body
        setTimeout(() => {
            app.kafka().produce('orders', { key: String(order.id), data: order })
        }, 50)
        res.statusCode = 204
    })

    // Test-only, not part of the page: answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
