import { app, type HttpRequest, type HttpResponse } from 'mokapi'

export default function() {
    // POST /pets stores what it receives and GET /pets returns it. Both handlers share the list.
    const pets: unknown[] = []
    app.api('Petstore').http()
        .post('/pets', (request: HttpRequest, response: HttpResponse) => {
            pets.push(request.body)
            response.data = request.body
        })
        .get('/pets', (request: HttpRequest, response: HttpResponse) => {
            response.data = pets
        })
}
