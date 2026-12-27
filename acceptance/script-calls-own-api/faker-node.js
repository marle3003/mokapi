import { app } from 'mokapi'
import { get } from 'mokapi/http'
import { findByName, ROOT_NAME } from 'mokapi/faker'

export default function() {
    // the data of /with-custom-faker-node is generated with this node of the script
    findByName(ROOT_NAME).children.push({
        name: 'tier',
        attributes: ['tier'],
        fake: () => 'gold'
    })

    app.http().get('/via-faker-node', (req, res) => {
        const answer = get('http://127.0.0.1:__HTTP__/with-custom-faker-node', { timeout: '5s' })
        res.data = { answer: answer.json() }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-faker-node', (req, res) => {
        res.body = 'ready'
    })
}
