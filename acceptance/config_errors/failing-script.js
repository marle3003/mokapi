import { on } from 'mokapi'

on('http', (request, response) => {
    if (request.api === 'Script Api') {
        response.data = 'from script'
    }
})

throw new Error('setup failed')

export default function () {}
