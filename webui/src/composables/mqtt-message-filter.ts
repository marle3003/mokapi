import { createMessageLogFilter, type MessageLogFilterContext, type MessageLogFilterValues } from '@/composables/message-log-filter'

export type MqttMessageFilterField = 'cluster' | 'topic' | 'clientId'
export type MqttMessageFilter = MessageLogFilterValues<MqttMessageFilterField>
export type MqttMessageFilterContext = MessageLogFilterContext

export const {
    defaultFilter,
    filterStorageKey,
    restoreFilter,
    loadFilter,
    saveFilter,
    toEventQuery,
    filterChips,
    removeFilter,
    fieldLabel,
    addableFields,
    fixedLabel,
    addressLabel,
} = createMessageLogFilter<MqttMessageFilterField>({
    storagePrefix: 'mqtt-messages-filter',
    addressKind: 'topic',
    fields: [
        { field: 'cluster', label: 'Cluster', trait: 'name', fixedBy: 'serviceName' },
        { field: 'topic', label: 'Topic', trait: 'topic', fixedBy: 'address' },
        { field: 'clientId', label: 'Client', trait: 'clientId', fixedBy: 'clientId' },
    ],
})
