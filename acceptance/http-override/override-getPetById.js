import { app, delay } from 'mokapi'

export default function() {
    // Override created in the dashboard: GET /pets/{petId} returns 503 after 500 ms.
    // priority -100 runs this handler after the others. Unlike the dashboard override,
    // a handler that calls stopPropagation() stops it.
    app.api('Petstore').http()
        .operation('getPetById', async (request, response) => {
            await delay(500)
            response.rebuild(503)
        }, { priority: -100 })
}
