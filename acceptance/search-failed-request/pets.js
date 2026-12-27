import { app } from 'mokapi'

export default function() {
    app.http().get('/pets/{id}', (request, response) => {
        console.log(`pet ${request.path.id} requested`)

        if (request.path.id === 13) {
            throw new Error('pet 13 is not in the shelter')
        }
        response.data = { name: 'Garfield' }
    })
}
