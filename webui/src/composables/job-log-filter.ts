import { createMessageLogFilter, type MessageLogFilterContext, type MessageLogFilterValues } from '@/composables/message-log-filter'

export type JobLogFilterField = 'name'
export type JobLogFilter = MessageLogFilterValues<JobLogFilterField>
export type JobLogFilterContext = MessageLogFilterContext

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
} = createMessageLogFilter<JobLogFilterField>({
    storagePrefix: 'job-jobs-filter',
    fields: [
        { field: 'name', label: 'Name', trait: 'name', fixedBy: 'jobName' },
    ],
})
