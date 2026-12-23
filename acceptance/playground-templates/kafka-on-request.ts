import { app, type HttpRequest, type HttpResponse } from 'mokapi'

export default function() {
    // POST /pets (addPet) produces a message to the topic pets of Pet Events.
    app.api('Petstore').http()
        .operation('addPet', (request: HttpRequest, response: HttpResponse) => {
            // Without data, Mokapi generates a message that is valid for the topic.
            app.api('Pet Events').kafka().produce('pets', {})
        })
}
