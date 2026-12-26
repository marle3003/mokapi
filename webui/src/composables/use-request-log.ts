import { computed, type Ref } from 'vue'
import { scrollSelectedRowIntoView, useLogSelection } from '@/composables/use-log-selection'
import { useFilteredLog } from '@/composables/use-filtered-log'

// What a request log is told by the place it is shown in: the client view of a cluster.
export interface RequestLogPlace {
    serviceName: string
    clientId: string
}

// The labels every request of the log has: the protocol, the event type (`request` for Kafka and MQTT,
// `connection` for WebSocket), the service and the client.
export function requestLogLabels(namespace: ServiceType, eventType: string, place: RequestLogPlace): Label[] {
    return [
        { name: 'namespace', value: namespace },
        { name: 'type', value: eventType },
        { name: 'name', value: place.serviceName },
        { name: 'clientId', value: place.clientId },
    ]
}

// The state of a request log that Kafka, MQTT and WebSocket share: its requests (see `useFilteredLog`,
// without a filter and "Only failed") and the selected row. `table` is the table of the log, which the
// arrow keys scroll. `T` is the data of a request.
export function useRequestLog<T>(namespace: ServiceType, eventType: string, place: RequestLogPlace, table: Ref<HTMLElement | null>) {
    const log = useFilteredLog(() => ({
        labels: requestLogLabels(namespace, eventType, place),
    }), { filtered: () => false })
    const { events } = log

    const requests = computed(() => events.value.map(event => ({ event, data: event.data as T })))

    const selection = useLogSelection('request', {
        ids: () => events.value.map(x => x.id),
        onMoved: () => scrollSelectedRowIntoView(table.value),
        page: () => log.paging.current,
    })

    return { ...log, requests, ...selection }
}
