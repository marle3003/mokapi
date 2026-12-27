import { app } from 'mokapi'

export default function() {
    app.http().get('/answered-by-other-script', (req, res) => {
        res.data = { name: 'other' }
    })

    // registered last: it answers 'ready' once the script has run completely
    app.http().get('/sim/ready-other', (req, res) => {
        res.body = 'ready'
    })
}
