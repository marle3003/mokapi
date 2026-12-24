import { createMessageLogFilter, type MessageLogFilterContext, type MessageLogFilterValues } from '@/composables/message-log-filter'

export type MailLogFilterField = 'service'
export type MailLogFilter = MessageLogFilterValues<MailLogFilterField>
export type MailLogFilterContext = MessageLogFilterContext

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
} = createMessageLogFilter<MailLogFilterField>({
    storagePrefix: 'mail-mails-filter',
    fields: [
        { field: 'service', label: 'Service', trait: 'name', fixedBy: 'serviceName' },
    ],
})
