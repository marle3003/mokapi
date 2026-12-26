import { createMessageLogFilter, type MessageLogFilterContext, type MessageLogFilterValues } from '@/composables/message-log-filter'

export type WebsocketMessageFilterField = 'service' | 'channel' | 'clientId'
export type WebsocketMessageFilter = MessageLogFilterValues<WebsocketMessageFilterField>
export type WebsocketMessageFilterContext = MessageLogFilterContext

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
} = createMessageLogFilter<WebsocketMessageFilterField>({
    storagePrefix: 'websocket-messages-filter',
    addressKind: 'channel',
    fields: [
        { field: 'service', label: 'Service', trait: 'name', fixedBy: 'serviceName' },
        { field: 'channel', label: 'Path', trait: 'channel', fixedBy: 'address' },
        { field: 'clientId', label: 'Client', trait: 'clientId', fixedBy: 'clientId' },
    ],
})
