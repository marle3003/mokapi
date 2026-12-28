import { events as httpEvents, configs as httpConfigs } from './http'
import { events as kafkaEvents, configs as kafkaConfigs } from './kafka'
import { events as mqttEvents } from './mqtt'
import { events as websocketEvents } from './websocket'
import { mailEvents } from './mail'
import { searches as ldapEvents } from './ldap'
import { jobs, config as jobConfig } from './jobs'
import { serviceFiles } from './service-files'
import type { ConfigFile } from './helpers'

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

export interface MockConfig extends ConfigFile {
    data: string
    filename: string
}

// The files of the services. /api/configs lists them and the files of configs.ts, which the search
// doesn't find, because its tests count the results.
export const configs: MockConfig[] = [
    ...Object.values(httpConfigs),
    ...Object.values(kafkaConfigs),
    ...Object.values(jobConfig),
    ...Object.values(serviceFiles)
]
