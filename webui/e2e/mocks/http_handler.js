import { on } from 'mokapi'
import { configs as kafkaConfigs } from './kafka.ts'
import { configs as httpConfigs } from './http'
import { fetch } from 'mokapi/http'
import { search } from './search'

const configs = {}

export default async function() {
    on('http', function(request, response) {

        switch (request.operationId) {
            case 'search': {
                const outcome = search(request.query)
                response.statusCode = outcome.status
                response.data = outcome.body
                break
            }
        }
    }, {tags: {name: "dashboard"}})

    for (const config of [...Object.values(httpConfigs),...Object.values(kafkaConfigs)]) {
        const r = await fetch(config.data)
        configs[config.id] = {
            data:   r.body,
            headers: {
                'Content-Disposition': `inline; filename="${config.filename}"`
            }
        }
    }
}
