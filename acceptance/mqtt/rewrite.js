import { app } from 'mokapi';

export default function() {
    app.mqtt().topic('sensors/normalized').message((msg) => {
        const reading = JSON.parse(msg.value);
        reading.unit = 'celsius';
        msg.value = JSON.stringify(reading);
    });

    // registered last: it answers 'ready' once the handler is registered
    app.http().get('/sim/ready-rewrite', (req, res) => {
        res.body = 'ready'
    });
}
