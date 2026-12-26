import { events as httpEvents, configs as httpConfigs } from './http'
import { events as kafkaEvents, configs as kafkaConfigs } from './kafka'
import { events as mqttEvents } from './mqtt'
import { events as websocketEvents } from './websocket'
import { mailEvents } from './mail'
import { searches as ldapEvents } from './ldap'
import { jobs, config as jobConfig } from './jobs'

// The data that the mock of the dashboard API lists, shared by dashboard.ts and by the search, so a
// search result and the event or file behind it are the same data.

export interface MockEvent {
    id: string
    traits: Record<string, string>
    time: string
    causedBy?: string
    failure?: { status: string, reason: string }
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- event data differs per namespace (http, kafka, mail, ...)
    data: any
}

// The events of /api/events, newest first like the real API lists them.
export const events: MockEvent[] = [
    ...httpEvents,
    ...kafkaEvents,
    ...mqttEvents,
    ...websocketEvents,
    ...mailEvents,
    ...ldapEvents,
    ...jobs
]

export interface MockConfig {
    id: string
    url: string
    provider: string
    time: string
    data: string
    filename: string
}

// The files of /api/configs.
export const configs: MockConfig[] = [
    ...Object.values(httpConfigs),
    ...Object.values(kafkaConfigs),
    ...Object.values(jobConfig)
]

const service = (path: string) => `http://localhost:8090/api/services/${path}`

// Files that /api/configs/{id} answers and the search finds, but /api/configs doesn't list, because
// the specs about the Configs view count the files of the list. One file for each other service,
// so a search for a service finds its file and Files has more results than All shows.
export const unlistedConfigs: MockConfig[] = [
    { id: 'c0f19000-0000-4000-8000-000000000001', url: 'file://books.json', filename: 'books.json', data: service('http/Books%20API') },
    { id: 'c0f19000-0000-4000-8000-000000000002', url: 'file://chat.json', filename: 'chat.json', data: service('http/Chat%20API') },
    { id: 'c0f19000-0000-4000-8000-000000000003', url: 'file://sensors.yml', filename: 'sensors.yml', data: service('mqtt/MQTT%20Temperature%20Sensor%20API') },
    { id: 'c0f19000-0000-4000-8000-000000000004', url: 'file://chat.asyncapi.yml', filename: 'chat.asyncapi.yml', data: service('websocket/WebSocket%20Chat%20API') },
    { id: 'c0f19000-0000-4000-8000-000000000005', url: 'file://mail.yml', filename: 'mail.yml', data: service('mail/Mail%20Testserver') },
    { id: 'c0f19000-0000-4000-8000-000000000006', url: 'file://directory.yml', filename: 'directory.yml', data: service('ldap/LDAP%20Testserver') }
].map(x => ({ ...x, provider: 'file', time: '2023-02-15T08:49:25.482366+01:00' }))
