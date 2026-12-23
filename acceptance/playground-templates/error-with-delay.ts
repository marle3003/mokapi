import { app, delay, type HttpRequest, type HttpResponse } from 'mokapi'

export default function() {
    // GET /pets (listPets): answer with the response 503 of the spec after 1000 ms.
    app.api('Petstore').http()
        .operation('listPets', async (request: HttpRequest, response: HttpResponse) => {
            await delay(1000)
            response.rebuild(503)
        })
}
