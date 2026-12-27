import { describe, expect, it } from 'vitest'
import {
  addableFields,
  defaultFilter,
  filterChips,
  filterStorageKey,
  fixedLabel,
  removeFilter,
  restoreFilter,
  toEventQuery,
  type JobLogFilter,
} from './job-log-filter'

function filterWith(changes: Partial<JobLogFilter>): JobLogFilter {
  return { ...defaultFilter(), ...changes }
}

describe('job log filter', () => {
  it('has the field name only', () => {
    expect(defaultFilter()).toEqual({ name: '', failed: false })
  })

  it('has the storage key job-jobs-filter', () => {
    expect(filterStorageKey({})).toBe('job-jobs-filter')
  })

  it('restores a saved filter and ignores corrupt values', () => {
    expect(restoreFilter('{"name":"cron"}')).toEqual(filterWith({ name: 'cron' }))
    expect(restoreFilter('{"name":1,"foo":"x"}')).toEqual(defaultFilter())
    expect(restoreFilter('{oops')).toEqual(defaultFilter())
    expect(restoreFilter(null)).toEqual(defaultFilter())
  })

  it('maps name to the trait name', () => {
    expect(toEventQuery(filterWith({ name: 'cron' }), {})).toEqual({
      labels: [{ name: 'name', value: 'cron' }],
    })
  })

  it('drops empty values', () => {
    expect(toEventQuery(defaultFilter(), {})).toEqual({})
  })

  it('shows the name as a chip', () => {
    expect(filterChips(filterWith({ name: 'cron' }), {}).map(c => c.label)).toEqual(['Name: cron'])
  })

  it('removes a field', () => {
    expect(removeFilter(filterWith({ name: 'cron' }), 'name')).toEqual(defaultFilter())
  })

  it('offers the name as long as it has no chip', () => {
    expect(addableFields(defaultFilter(), {}).map(f => f.field)).toEqual(['name'])
    expect(addableFields(filterWith({ name: 'cron' }), {})).toEqual([])
  })
})

describe('job log filter of one job', () => {
  const context = { jobName: 'every' }

  it('fixes the name: neither chip nor query nor field to add, the job says it', () => {
    const filter = filterWith({ name: 'cron' })

    expect(filterChips(filter, context)).toEqual([])
    expect(toEventQuery(filter, context)).toEqual({})
    expect(addableFields(defaultFilter(), context)).toEqual([])
  })

  it('has the name of the job as label of every run', () => {
    expect(fixedLabel('jobName', context)).toEqual([{ name: 'name', value: 'every' }])
    expect(fixedLabel('jobName', {})).toEqual([])
  })

  it('keeps Only failed in the query', () => {
    expect(toEventQuery(filterWith({ failed: true }), context)).toEqual({ failed: true })
  })

  it('is saved once for all jobs, as Only failed is', () => {
    expect(filterStorageKey(context)).toBe(filterStorageKey({}))
  })
})
