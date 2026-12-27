import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { fact, single, text } from '@/test-support/dom-queries'
import type { MockEvent } from '@/test-support/dashboard-api'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let JobDetailPanel: typeof import('./JobDetailPanel.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const success = '7001'
const failed = '7002'
const warning = '81344'
const withoutLogs = '7004'
const failedWithLog = '8134'
// no `logs` at all, and a limit of -1: it runs without one
const withoutLogsAtAll = '8234'
const everyFileKey = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21'

// a run that failed with console.error and no exception: the backend sets a failure for it too
const consoleError = {
  id: '9001',
  traits: { namespace: 'job', name: 'import', jobId: 'f-0' },
  time: '2025-05-01T09:00:00Z',
  failure: { status: 'Error', reason: 'stock file is missing' },
  data: {
    schedule: '15m', maxRuns: -1, runs: 4, nextRun: '2025-05-01T09:15:00Z', duration: 40,
    logs: [{ level: 'log', message: 'reading stock' }, { level: 'error', message: 'stock file is missing' }],
    tags: { name: 'import', file: 'import.js', fileKey: 'f' },
  },
} as unknown as MockEvent

async function mountPanel(eventId: string, props: Record<string, unknown> = {}, location?: Parameters<typeof api.mountAt>[2]) {
  const { wrapper, router } = await api.mountAt(JobDetailPanel, { eventId, ...props }, location)
  return { panel: wrapper, el: wrapper.element as HTMLElement, router }
}

const occurrences = (haystack: string, needle: string) => haystack.split(needle).length - 1

describe('JobDetailPanel', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    JobDetailPanel = (await import('./JobDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  describe('head', () => {
    it('names the number of the run with its limit above the name of the job', async () => {
      const { el } = await mountPanel(success)

      expect(text(el.querySelector('.job-kind'))).toBe('Run 3 / 10')
      expect(text(el.querySelector('h2'))).toBe('every')
    })

    it.each([[withoutLogsAtAll, 'Run 1'], ['7003', 'Run 4']])('counts the run %s of a job without a limit as a plain number', async (id, kind) => {
      const { el } = await mountPanel(id)

      expect(text(el.querySelector('.job-kind'))).toBe(kind)
    })

    it('has no sub tabs, the content is one page', async () => {
      const { el } = await mountPanel(success)

      expect(el.querySelector('[role="tab"], [role="tablist"]')).toBeNull()
    })
  })

  describe('a failed run', () => {
    it('shows its error once, as a box above the facts', async () => {
      const { el } = await mountPanel(failed)

      const box = el.querySelectorAll('.problem-why')
      expect(box).toHaveLength(1)
      expect(text(box[0].querySelector('strong'))).toBe('Error')
      expect(text(box[0].querySelector('p'))).toBe('connection refused')
      expect(occurrences(el.textContent!, 'connection refused')).toBe(1)
      expect(box[0].compareDocumentPosition(el.querySelector('dl.job-facts')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('leaves the status out of the facts, the box says it', async () => {
      const { el } = await mountPanel(failed)

      expect(fact(el, 'Status')).toBeUndefined()
      expect(text(fact(el, 'Time'))).toBe(formatDateTime('2025-05-01T08:59:00Z'))
    })

    it('shows its error once above the facts, and its error log as one line with the level as text and a link in the message', async () => {
      const { el } = await mountPanel(failedWithLog)

      const box = single([...el.querySelectorAll('.problem-why')], 'the error box')
      expect(text(box)).toContain('There was an error')
      expect(occurrences(el.textContent!, 'There was an error')).toBe(1)
      expect(box.compareDocumentPosition(el.querySelector('dl.job-facts')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      const line = single([...el.querySelectorAll('.run-logs > div')], 'the log lines')
      expect(text(line.querySelector('b'))).toBe('error')
      expect(text(line.querySelector('span'))).toContain('an error message, see')
      expect(line.querySelector('a')?.getAttribute('href')).toBe('https://mokapi.io')
    })

    it('has no box for a run that only logged with console.error, its status is Error in the facts and the text is in the logs', async () => {
      api.stubDashboardFetch([consoleError])

      const { el } = await mountPanel(consoleError.id)

      expect(el.querySelector('.problem-why')).toBeNull()
      expect(text(fact(el, 'Status'))).toBe('Error')
      expect(fact(el, 'Status')!.querySelector('.run-error')).not.toBeNull()
      expect(occurrences(el.textContent!, 'stock file is missing')).toBe(1)
    })
  })

  describe('facts', () => {
    it('shows status, time, duration, schedule and the script of a successful run, without a box', async () => {
      const { el } = await mountPanel(success)

      expect(el.querySelector('.problem-why')).toBeNull()
      expect(text(fact(el, 'Status'))).toBe('Success')
      expect(text(fact(el, 'Time'))).toBe(formatDateTime('2025-05-01T09:00:00Z'))
      expect(text(fact(el, 'Duration'))).toBe('1.5 s')
      expect(text(fact(el, 'Schedule'))).toBe('every 1m')
      expect(text(fact(el, 'Script'))).toBe('every.js')
    })

    it('links the script to its config', async () => {
      const { el, router } = await mountPanel(success)

      expect(fact(el, 'Script')!.querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'config', params: { id: everyFileKey } }).href)
    })

    it('says a cron schedule as such', async () => {
      const { el } = await mountPanel('7003')

      expect(text(fact(el, 'Schedule'))).toBe('cron 0 * * * *')
    })

    it('shows a warning as the status of the run', async () => {
      const { el } = await mountPanel(warning)

      expect(text(fact(el, 'Status'))).toBe('Warning')
      expect(fact(el, 'Status')!.querySelector('.run-warning')).not.toBeNull()
    })
  })

  describe('logs', () => {
    it('shows the level of each line as text, then the message', async () => {
      const { el } = await mountPanel(success)

      const lines = [...el.querySelectorAll('.run-logs > div')].map(line => [...line.children].map(part => text(part)))
      expect(lines).toEqual([['info', 'sync started'], ['debug', 'fetched 12 items from https://mokapi.io/api']])
    })

    it('marks warn and error lines, and makes a link of an address in a message', async () => {
      const { el } = await mountPanel(warning)

      const line = el.querySelector('.run-logs > div')!
      expect(line.classList).toContain('warn')
      expect(text(line.querySelector('b'))).toBe('warn')
      expect(text(line.querySelector('span'))).toContain('a warning message, see')
      expect(line.querySelector('a')!.getAttribute('href')).toBe('https://mokapi.io')
      expect(el.querySelector('.problem-why')).toBeNull()
    })

    it('is a region named Logs', async () => {
      const { el } = await mountPanel(success)

      const heading = el.querySelector('h3')!
      expect(text(heading)).toBe('Logs')
      expect(heading.closest('section')!.getAttribute('aria-labelledby')).toBe(heading.id)
    })

    it.each([[failed, 'every'], [withoutLogs, 'cleanup'], [withoutLogsAtAll, 'cron']])('says what fills the logs of the run %s that logged nothing, under the name %s', async (id, name) => {
      const { el } = await mountPanel(id)

      expect(text(el.querySelector('h2'))).toBe(name)
      expect(text(el.querySelector('.run-logs-section h3'))).toBe('Logs')
      expect(el.querySelector('.run-logs')).toBeNull()
      expect(text(el.querySelector('.run-logs-section p'))).toBe('This run logged nothing. Use console.log() in the script to see values here.')
    })
  })

  describe('Show in Timeline', () => {
    it('opens the Timeline with the run selected', async () => {
      const { el, router } = await mountPanel(success)

      const link = [...el.querySelectorAll('a')].find(a => text(a) === 'Show in Timeline')!
      expect(link.getAttribute('href')).toBe(router.resolve({ name: 'timeline', query: { event: success } }).href)
    })

    it('is left out in the Timeline itself', async () => {
      const { el } = await mountPanel(success, {}, { name: 'timeline', query: { event: success } })

      expect([...el.querySelectorAll('a')].map(a => text(a))).not.toContain('Show in Timeline')
    })
  })

  describe('in a log', () => {
    it('leads back to the job and steps to the newer and the older run', async () => {
      const { panel } = await mountPanel(success, { back: 'every', neighbours: { newer: true, older: false } })

      const buttons = panel.findAll('button').map(b => b.text())
      expect(buttons).toContain('every')
      expect(buttons).toContain('Newer')
      expect(panel.findAll('button').find(b => b.text() === 'Older')!.attributes('aria-disabled')).toBe('true')

      await panel.findAll('button').find(b => b.text() === 'Newer')!.trigger('click')
      await panel.findAll('button').find(b => b.text() === 'every')!.trigger('click')

      expect(panel.emitted('neighbour')).toEqual([['newer']])
      expect(panel.emitted('close')).toHaveLength(1)
    })

    it('shows the back button only below 760 px for a log that has the runs beside it', async () => {
      const { panel } = await mountPanel(success, { back: 'Runs', backNarrowOnly: true })

      expect(panel.get('.log-detail-back').classes()).toContain('narrow-only')
    })

    it('is the only root, so the attribute of the Timeline and the search reaches its shell', async () => {
      const { el } = await mountPanel(success, { embedded: true })

      expect(el.classList).toContain('log-detail-panel')
      expect(el.classList).toContain('is-embedded')
    })
  })

  it('says Run not found with the note on the event store for a run that is gone', async () => {
    const { el } = await mountPanel('unknown')
    await flushPromises()

    expect(text(el.querySelector('h2'))).toBe('Run not found')
    expect(text(el)).toContain('Mokapi keeps only the latest events')
    expect(text(el)).not.toContain('Full details')
  })
})
