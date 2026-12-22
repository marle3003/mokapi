import { driveHttp } from './drive-http.ts';
import { driveKafka } from './drive-kafka.ts';
import { driveMqtt } from './drive-mqtt.ts';
import { driveWebsocket } from './drive-websocket.ts'
import { driveMail } from './drive-mail.ts';
import { driveLdap } from './drive-ldap.ts';

// The Kafka client stays connected, the caller closes it with closeKafka() when it is done.
export async function driveAll() {
    // Kafka first: it creates the topics shipments.eu.updates and shipments.us.updates, which the
    // order handler of the Petstore script produces to
    await driveKafka();
    await driveHttp();
    await driveMqtt();
    await driveWebsocket();
    await driveMail();
    await driveLdap();
}
