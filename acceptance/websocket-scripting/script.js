// The WebSocket scripting page (docs/websocket/scripting.md) shows this script.
import { app, every } from 'mokapi'

export default function() {
    app.websocket().channel('/chat/{roomId}')
        // A new client gets a welcome message
        .connect((event) => {
            const room = event.channel.params['roomId']
            console.log(`Client joined ${room}`)
            event.reply({ user: 'server', text: `Welcome to ${room}` })
        }, { tags: { feature: 'welcome' } })
        .message((event) => {
            console.log(`${event.message.user}: ${event.message.text}`)
            // /ping is answered to the sender only
            if (event.message.text === '/ping') {
                event.reply({ user: 'server', text: 'pong' })
                return
            }
            // everything else goes to all clients in the room
            event.broadcast(event.message)
        }, { tags: { feature: 'chat' } })
        // The other clients learn that someone left
        .close((event) => {
            const room = event.channel.params['roomId']
            console.log(`Client left ${room}`)
            event.broadcast({ user: 'server', text: `Someone left ${room}` })
        }, { tags: { feature: 'leave' } })

    // A job pushes a generated update to all clients every 10 seconds
    every('10s', () => {
        app.websocket().send('/updates')
    })

    // An HTTP request pushes its body as an update. send() validates the message for
    // every connected client and throws if it is invalid
    app.http().post('/updates', (req, res) => {
        try {
            app.websocket().send('/updates', req.body)
            res.statusCode = 204
        } catch (e) {
            res.statusCode = 422
            res.data = String(e)
        }
    })

    // Test-only, not part of the page: a script that catches the error of an invalid reply() or client.send()
    app.websocket().channel('/strict/{caseId}')
        .connect((event) => {
            if (event.channel.params['caseId'] !== 'reply') return
            try {
                event.reply({ symbol: 'UMBR' })
            } catch (e) {
                event.reply({ symbol: 'ACME', price: 1, caught: String(e) })
            }
        })
        .message((event) => {
            try {
                event.client.send({ symbol: 'UMBR' })
            } catch (e) {
                event.reply({ symbol: 'ACME', price: 2 })
            }
        })

    // Test-only, not part of the page: reports what a script can read from the error of an invalid send()
    app.http().post('/sim/send-error', (req, res) => {
        try {
            app.websocket().send('/updates', req.body)
            res.statusCode = 204
        } catch (e) {
            res.statusCode = 422
            res.data = `${e instanceof Error}: ${e.message}`
        }
    })

    // Test-only, not part of the page: answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
