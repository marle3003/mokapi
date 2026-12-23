import { app, type HttpRequest, type HttpResponse } from 'mokapi'

export default function() {
    // This middleware runs for every request of Petstore.
    app.api('Petstore').http()
        .use((request: HttpRequest, response: HttpResponse) => {
            console.log(`${request.method} ${request.url.path}`)
            response.headers['X-Handled-By'] = 'Mokapi'
        })
}
