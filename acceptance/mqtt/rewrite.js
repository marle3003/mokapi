import { app } from 'mokapi';

export default function() {
    app.mqtt().topic('sensors/normalized').message((msg) => {
        const reading = JSON.parse(msg.value);
        reading.unit = 'celsius';
        msg.value = JSON.stringify(reading);
    });
}
