import mqtt from 'mqtt';

export async function driveMqtt(): Promise<void> {
    // The session outlives the connection, so the client stays listed in the dashboard after DISCONNECT.
    const client = mqtt.connect('mqtt://localhost:1883', {
        protocolVersion: 5,
        properties: { sessionExpiryInterval: 3600 }
    })

    await new Promise<void>((resolve, reject) => {
        client.on('connect', () => {
            console.log('mqtt: subscribe topic')

            client.subscribe('sensors/12345/data', (err) => {
                if (err) {
                    console.error('mqtt: ', err)
                    reject(err);
                    return;
                }

                console.log('mqtt: publish message')
                // the sensor asks for an acknowledgement on its own topic, matched by the correlation data
                client.publish('sensors/12345/data', JSON.stringify({
                    temp: 24,
                    timestamp: '2026-02-13T09:49:25.482366+01:00'
                }), {
                    qos: 1,
                    properties: {
                        contentType: 'application/json',
                        responseTopic: 'sensors/12345/ack',
                        correlationData: Buffer.from('req-1'),
                        messageExpiryInterval: 60
                    }
                });
            });
        });

        client.on('message', (topic, message) => {
            console.log(message.toString());
            client.end();
            resolve();
        });

        client.on('error', (err) => {
            console.error('mqtt: ', err)
            reject(err);
        });
    });
}