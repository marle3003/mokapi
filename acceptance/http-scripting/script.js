// The HTTP scripting page (docs/http/scripting.md) shows this script.
import { app, delay } from 'mokapi'

export default function() {
    // A specific response for one pet, generated data for all others
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 12) {
            response.data = {
                id: 12,
                name: 'Garfield',
                photoUrls: ['https://example.com/garfield.png'],
                status: 'available'
            }
        }
    })

    // Change only one field of the generated response
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 10) {
            response.data.name = 'Bello'
        }
    })

    // An error for a specific request
    app.http().get('/pet/{petId}', (request, response) => {
        if (request.path.petId === 999) {
            response.statusCode = 404
        }
    })

    // A slow response for one pet
    app.http().get('/pet/{petId}', async (request, response) => {
        if (request.path.petId === 5) {
            await delay('2s')
        }
    })

    // State across requests: POST stores the pet, GET returns it
    const pets = {}

    app.http().post('/pet', (request, response) => {
        pets[request.body.id] = request.body
        response.data = request.body
    })

    app.http().get('/pet/{petId}', (request, response) => {
        const pet = pets[request.path.petId]
        if (pet) {
            response.data = pet
        }
    })

    // A middleware for all endpoints
    app.http().use((request, response) => {
        response.headers['Cache-Control'] = 'no-store'
    })
}
