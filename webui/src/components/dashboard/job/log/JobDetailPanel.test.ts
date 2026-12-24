import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, field, openTab, selectedTab, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let JobDetailPanel: typeof import('./JobDetailPanel.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const success = '7001'
const failed = '7002'

async function mountPanel(eventId: string) {
  const { wrapper } = await api.mountAt(JobDetailPanel, { eventId })
  return wrapper
}

describe('JobDetailPanel', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    JobDetailPanel = (await import('./JobDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('starts with status and reason of a failed run', async () => {
    const panel = await mountPanel(failed)

    const why = panel.element.querySelector('.problem-why')!
    expect(text(why.querySelector('strong'))).toBe('Error')
    expect(text(why.querySelector('p'))).toBe('connection refused')
    expect(why.compareDocumentPosition(field(panel.element, 'Name')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('shows status, name and time of a successful run without that box', async () => {
    const panel = await mountPanel(success)

    expect(panel.element.querySelector('.problem-why')).toBeNull()
    expect(text(field(panel.element, 'Status'))).toBe('Success')
    expect(text(field(panel.element, 'Name'))).toBe('every')
    expect(text(field(panel.element, 'Time'))).toBe(formatDateTime('2025-05-01T09:00:00Z'))
  })

  it('has the sub tabs Logs and Details, Logs is selected', async () => {
    const panel = await mountPanel(success)

    expect(tabNames(panel)).toEqual(['Logs', 'Details'])
    expect(selectedTab(panel)).toEqual(['Logs'])
    expect(text(content(panel))).toContain('sync started')

    await openTab(panel, 'Details')

    expect(text(field(content(panel), 'Schedule'))).toBe('1m')
    expect(text(field(content(panel), 'Runs'))).toBe('3 / 10')
  })

  it('shows the not found state for a run that is gone', async () => {
    const panel = await mountPanel('unknown')
    await flushPromises()

    expect(text(panel.element)).toContain('Job not found')
    expect(text(panel.element)).not.toContain('Full details')
  })
})
