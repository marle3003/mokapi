import { app, webhook } from 'mokapi'

// webhook() blocks the script until the receiver answered. That is why the first receiver,
// POST /user of the Petstore, must not be handled by this script: petstore.ts handles it in
// its own event loop.
export default function() {
    app.http().post('/user/createWithArray', (request) => {
        const user = request.body[0]

        webhook('newUser', 'http://localhost/v2/user', { data: user })

        // nobody listens on this port, the short timeout keeps the demo from waiting for the default 60s
        try {
            webhook('newUser', 'http://localhost:1/hooks', { data: user, timeout: '1s' })
        } catch (e) {
            console.log(`[Webhook] ${e}`)
        }
    })
}
