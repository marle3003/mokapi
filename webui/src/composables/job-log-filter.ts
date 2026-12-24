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
} = createMessageLogFilter<JobLogFilterField>({
    storagePrefix: 'job-jobs-filter',
    fields: [
        { field: 'name', label: 'Name', trait: 'name' },
    ],
})

// Sets the Name chip of the jobs log to the job, as it is stored when the log opens next.
export function filterByJobName(name: string) {
    saveFilter(filterStorageKey({}), { ...defaultFilter(), name })
}
