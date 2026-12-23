import { app, type HttpRequest, type HttpResponse } from 'mokapi'

export default function() {
    // GET /pets/{petId} (getPetById): return the response 404 of the spec with its example.
    app.api('Petstore').http()
        .operation('getPetById', (request: HttpRequest, response: HttpResponse) => {
            response.statusCode = 404
            response.data = {
                message: 'Pet not found'
            }
        })
}
