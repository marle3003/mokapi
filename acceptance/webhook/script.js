import { app, webhook } from 'mokapi'

export default function() {
    // Notify another system after a pet was added
    app.http().post('/pets', (request, response) => {
        const result = webhook('newPet', '__RECEIVER__/hooks?source=mokapi', {
            query: { event: 'created' },
            cookies: { session: 'abc' },
            headers: { 'X-Signature': 'sig' },
            data: { id: 1 }
        })
        response.data = { webhookStatus: result.statusCode }
    })
}
