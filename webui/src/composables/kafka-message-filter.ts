import { createMessageLogFilter, type MessageLogFilterContext, type MessageLogFilterValues } from '@/composables/message-log-filter'

export type KafkaMessageFilterField = 'cluster' | 'topic' | 'partition' | 'clientId'
export type KafkaMessageFilter = MessageLogFilterValues<KafkaMessageFilterField>
export type KafkaMessageFilterContext = MessageLogFilterContext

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
} = createMessageLogFilter<KafkaMessageFilterField>({
    storagePrefix: 'kafka-messages-filter',
    addressKind: 'topic',
    fields: [
        { field: 'cluster', label: 'Cluster', trait: 'name', fixedBy: 'serviceName' },
        { field: 'topic', label: 'Topic', trait: 'topic', fixedBy: 'address' },
        { field: 'partition', label: 'Partition', trait: 'partition' },
        { field: 'clientId', label: 'Client', trait: 'clientId', fixedBy: 'clientId' },
    ],
})
