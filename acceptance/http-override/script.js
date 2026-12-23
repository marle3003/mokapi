// The user's script: every pet and every toy is answered with 404. The handlers of pet 7 and
// toy 7 stop the handlers that would run after them.
import { app } from 'mokapi'

export default function() {
    for (const path of ['/pets/{petId}', '/toys/{toyId}']) {
        app.api('Petstore').http().get(path, (request, response) => {
            response.statusCode = 404
            if (request.path.petId === 7 || request.path.toyId === 7) {
                response.stopPropagation()
            }
        })
    }
}
