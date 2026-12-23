import { describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { mount } from '@vue/test-utils'

const playgroundJob: JobInfo = {
  id: 'job-2',
  name: 'sync',
  schedule: 'every 10m',
  maxRuns: 0,
  runs: 0,
  state: 'scheduled',
  tags: { file: 'playground:///orders.ts', fileKey: 'def' },
}

const job: JobInfo = {
  id: 'job-1',
  name: 'cleanup',
  schedule: 'every 5m',
  maxRuns: 0,
  runs: 2,
  state: 'scheduled',
  tags: { file: 'jobs.js', fileKey: 'abc' },
  lastRun: { eventId: 'event-1', time: '2024-01-01T10:00:00Z', duration: 10, status: 'success' },
}

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getJobs: () => ({ data: ref([job, playgroundJob]), isLoading: ref(false), close: vi.fn() }) }) }),
  getRouteName: (name: string) => computed(() => name),
}))

import JobOverview from './JobOverview.vue'

function mountOverview() {
  return mount(JobOverview, {
    global: { stubs: { RouterLink: { template: '<a class="router-link"><slot /></a>' } } },
  })
}

describe('JobOverview', () => {
  it('selects the job once when its name button is clicked', async () => {
    const overview = mountOverview()

    await overview.findAll('button.row-link')[0].trigger('click')

    expect(overview.emitted('select')).toEqual([['cleanup']])
  })

  it('selects the job when another cell of the row is clicked', async () => {
    const overview = mountOverview()

    await overview.findAll('tbody td')[1].trigger('click')

    expect(overview.emitted('select')).toEqual([['cleanup']])
  })

  it('does not select the job when a link is clicked', async () => {
    const overview = mountOverview()

    for (const link of overview.findAll('a.router-link')) {
      await link.trigger('click')
    }

    expect(overview.emitted('select')).toBeUndefined()
  })

  it('shows the file of a playground script with its URL and a badge, other files as they are', () => {
    const overview = mountOverview()

    const files = overview.findAll('tbody tr').map(row => row.findAll('td')[6])
    expect(files.map(file => file.text())).toEqual(['jobs.js', 'playground:/orders.ts playground'])
    expect(files.map(file => file.findAll('.badge').length)).toEqual([0, 1])
  })
})
