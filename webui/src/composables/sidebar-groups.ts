// failedMetric: only HTTP and WebSocket count failures, the other protocols have no counter for them yet
const protocols: { type: ServiceType, title: string, countMetric: string, failedMetric?: string }[] = [
    { type: 'http', title: 'HTTP', countMetric: 'requests_total', failedMetric: 'requests_errors_total' },
    { type: 'kafka', title: 'Kafka', countMetric: 'messages_total' },
    { type: 'mqtt', title: 'MQTT', countMetric: 'messages_total' },
    { type: 'websocket', title: 'Websocket', countMetric: 'messages_total', failedMetric: 'messages_error_total' },
    { type: 'mail', title: 'Mail', countMetric: 'mails_total' },
    { type: 'ldap', title: 'LDAP', countMetric: 'requests_total' },
]

export interface SidebarService {
    name: string
    count: number
    /** Number of failed requests or messages, 0 if none. `undefined` for protocols that don't count failures. */
    failed?: number
}

export interface SidebarGroup {
    type: ServiceType
    title: string
    services: SidebarService[]
}

// services must already be sorted by name (see getServices of the dashboard)
export function buildSidebarGroups(services: Service[], activeServices: string[]): SidebarGroup[] {
    return protocols
        .filter(p => activeServices.includes(p.type))
        .map(p => ({
            type: p.type,
            title: p.title,
            services: services
                .filter(s => s.type === p.type)
                .map(s => ({
                    name: s.name,
                    count: s.metrics?.[p.countMetric] ?? 0,
                    failed: p.failedMetric ? (s.metrics?.[p.failedMetric] ?? 0) : undefined,
                })),
        }))
}
