import type { MockConfig } from './dashboard-data'

const service = (path: string) => `http://localhost:8090/api/services/${path}`

const file = (id: string, filename: string, path: string): MockConfig => ({
    id, url: `file://${filename}`, filename, data: service(path), provider: 'file', time: '2023-02-15T08:49:25.482366+01:00'
})

// The files of the services that the mocks have no other files for. Like Mokapi, a service answers with its files and
// /api/configs lists them, so the Configs view and the search find them.
export const serviceFiles = {
    books: file('c0f19000-0000-4000-8000-000000000001', 'books.json', 'http/Books%20API'),
    chat: file('c0f19000-0000-4000-8000-000000000002', 'chat.json', 'http/Chat%20API'),
    mqtt: file('c0f19000-0000-4000-8000-000000000003', 'sensors.yml', 'mqtt/MQTT%20Temperature%20Sensor%20API'),
    websocket: file('c0f19000-0000-4000-8000-000000000004', 'chat.asyncapi.yml', 'websocket/WebSocket%20Chat%20API'),
    mail: file('c0f19000-0000-4000-8000-000000000005', 'mail.yml', 'mail/Mail%20Testserver'),
    ldap: file('c0f19000-0000-4000-8000-000000000006', 'directory.yml', 'ldap/LDAP%20Testserver')
}
