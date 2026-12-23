import { app, type HttpRequest, type HttpResponse } from 'mokapi'
import { fake } from 'mokapi/faker'

export default function() {
    // GET /pets/{petId} (getPetById): response.data is generated from the schema of the response 200.
    app.api('Petstore').http()
        .operation('getPetById', (request: HttpRequest, response: HttpResponse) => {
            response.data = fake({
                $ref: '#/components/schemas/Pet',
                type: 'object',
                required: ['id', 'name'],
                properties: {
                    id: {
                        type: 'integer',
                        format: 'int64'
                    },
                    name: {
                        type: 'string'
                    }
                }
            })
        })
}
