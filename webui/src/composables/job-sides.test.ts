import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ref(name) }))

import { jobLink, jobSidesOf, jobsPage, jobsTabLink, runLink, withoutJobChip } from './job-sides'
import type { SidesRoute } from './service-sides'

const script = '31646432-3431-6334-6364-336664316464'
const job = `${script}-0`
const otherJob = `${script}-1`

function route(query: SidesRoute['query'] = {}, hash = '', name = 'jobs'): SidesRoute {
  return { name, params: {}, hash, query }
}

describe('jobSidesOf', () => {
  it.each([
    ['without hash and query', {}, '', { tab: 'tab-jobs', detail: 'overview' }],
    ['#tab-jobs', {}, '#tab-jobs', { tab: 'tab-jobs', detail: 'overview' }],
    ['#tab-runs', {}, '#tab-runs', { tab: 'tab-runs', detail: 'overview' }],
    ['an unknown hash', {}, '#tab-other', { tab: 'tab-jobs', detail: 'overview' }],
    ['?entry=<job>', { entry: job }, '', { tab: 'tab-jobs', entry: job, detail: 'job' }],
    ['?entry=<job>&job=<run>', { entry: job, job: '7001' }, '', { tab: 'tab-runs', entry: job, run: '7001', chip: job, detail: 'run' }],
    ['?job=<run>', { job: '7001' }, '', { tab: 'tab-runs', run: '7001', detail: 'run' }],
  ])('reads %s', (_, query, hash, sides) => {
    expect(jobSidesOf(route(query, hash))).toEqual(sides)
  })

  describe('right side', () => {
    it.each([
      [{}, 'overview'],
      [{ entry: job }, 'job'],
      [{ job: '7001' }, 'run'],
      [{ entry: job, job: '7001' }, 'run'],
    ])('for %j is the %s', (query, detail) => {
      expect(jobSidesOf(route(query))?.detail).toBe(detail)
    })
  })

  describe('old links', () => {
    it('?job=<run>#tab-jobs lands on the run, a selected run always shows the runs', () => {
      expect(jobSidesOf(route({ job: '7001' }, '#tab-jobs'))).toMatchObject({ tab: 'tab-runs', run: '7001' })
    })

    it('?job=<run>#tab-runs is the same as without the hash', () => {
      expect(jobSidesOf(route({ job: '7001' }, '#tab-runs'))).toEqual(jobSidesOf(route({ job: '7001' })))
    })

    it('takes the first value of a repeated parameter', () => {
      expect(jobSidesOf(route({ job: ['7001', '7002'] }))?.run).toBe('7001')
    })

    it('ignores an empty parameter', () => {
      expect(jobSidesOf(route({ entry: '', job: '' }))).toEqual({ tab: 'tab-jobs', detail: 'overview' })
    })

    it('ignores a run if a log of higher priority selects a row, as the log does', () => {
      expect(jobSidesOf(route({ request: 'r1', job: '7001' }))?.run).toBeUndefined()
    })
  })

  it('shows the runs of a job under the chip, on the tab Runs', () => {
    expect(jobSidesOf(route({ entry: job }, '#tab-runs'))).toEqual({ tab: 'tab-runs', entry: job, chip: job, detail: 'job' })
    expect(jobSidesOf(route({ entry: job }, '#tab-runs'))?.chip).toBe(job)
    expect(jobSidesOf(route({ entry: job, job: '7001' }))?.chip).toBe(job)
  })

  it('has no chip without a job or on the tab Jobs', () => {
    expect(jobSidesOf(route({ job: '7001' }))?.chip).toBeUndefined()
    expect(jobSidesOf(route({ entry: job }))?.chip).toBeUndefined()
  })

  it('knows the demo dashboard', () => {
    expect(jobSidesOf(route({ entry: job }, '', 'jobs-demo'))).toEqual({ tab: 'tab-jobs', entry: job, detail: 'job' })
  })

  it.each(['job', 'job-demo', 'httpService', 'timeline', undefined])('is none for the route %s, the full view of a run keeps its page', name => {
    expect(jobSidesOf({ name, params: {}, hash: '', query: { entry: job } })).toBeUndefined()
  })
})

describe('links', () => {
  it('opens a tab: the other parameters stay, the selection of job and run goes', () => {
    expect(jobsTabLink('tab-runs', { entry: job, job: '7001', refresh: '5' })).toEqual({ name: 'jobs', query: { refresh: '5' }, hash: '#tab-runs' })
    expect(jobsTabLink('tab-jobs', {})).toEqual({ name: 'jobs', query: {}, hash: '#tab-jobs' })
  })

  it('is the page without job and run, where a tab leads from them', () => {
    expect(jobsPage({ entry: job, job: '7001', refresh: '5' })).toEqual({ name: 'jobs', query: { refresh: '5' } })
  })

  it('opens a job, a run of the job before it is gone', () => {
    expect(jobLink(otherJob, { entry: job, job: '7001', refresh: '5' })).toEqual({ name: 'jobs', query: { entry: otherJob, refresh: '5' }, hash: '' })
  })

  it('opens a run of a job', () => {
    expect(runLink('7001', job, { entry: otherJob, refresh: '5' })).toEqual({ name: 'jobs', query: { entry: job, job: '7001', refresh: '5' }, hash: '' })
  })

  it('opens a run of any job, without the job that the user may have come from', () => {
    expect(runLink('7001', undefined, { entry: job })).toEqual({ name: 'jobs', query: { job: '7001' }, hash: '' })
  })

  it('drops the job chip and keeps run, tab and other parameters', () => {
    expect(withoutJobChip({ entry: job, job: '7001', refresh: '5' }, '')).toEqual({ name: 'jobs', query: { job: '7001', refresh: '5' }, hash: '' })
    expect(withoutJobChip({ entry: job }, '#tab-runs')).toEqual({ name: 'jobs', query: {}, hash: '#tab-runs' })
  })
})
