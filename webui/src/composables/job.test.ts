import { describe, expect, it } from 'vitest'
import {
  failedJobCount, filterJobs, formatCountdown, hasNextRun, jobFacts, jobFailed, jobStateNote, jobStatus, jobStateLabel,
  nextRunText, nextRuns, notRunYet, notRunYetText, olderRunsGone, pageOfBar, runBars, runSummary, runTitle,
  runsLabel, scheduleLabel,
} from './job'

function jobWith(changes: Partial<JobExecution> | { logs: null, error?: null }): JobExecution {
  return { schedule: '1m', maxRuns: -1, runs: 1, nextRun: '', duration: 1, tags: {}, logs: [], ...changes } as JobExecution
}

describe('jobStatus', () => {
  it('is Success without logs and error', () => {
    expect(jobStatus(jobWith({ logs: [{ level: 'info', message: 'ok' }] }))).toBe('Success')
    expect(jobStatus(jobWith({ logs: [] }))).toBe('Success')
  })

  it('is Success when the backend sends logs: null', () => {
    expect(jobStatus(jobWith({ logs: null, error: null }))).toBe('Success')
  })

  it('is Error when the job has an error', () => {
    expect(jobStatus(jobWith({ error: { message: 'failed' } }))).toBe('Error')
  })

  it('is Error when a log has the level error', () => {
    expect(jobStatus(jobWith({ logs: [{ level: 'warn', message: 'w' }, { level: 'error', message: 'e' }] }))).toBe('Error')
  })

  it('is Warning when a log has the level warn', () => {
    expect(jobStatus(jobWith({ logs: [{ level: 'debug', message: 'd' }, { level: 'warn', message: 'w' }] }))).toBe('Warning')
  })
})

describe('runsLabel', () => {
  it('shows the max runs when there are any', () => {
    expect(runsLabel(3, 10)).toBe('3 / 10')
  })

  it('shows only the runs without a limit', () => {
    expect(runsLabel(3, 0)).toBe('3')
    expect(runsLabel(3, -1)).toBe('3')
    expect(runsLabel(3, undefined)).toBe('3')
  })
})

describe('hasNextRun', () => {
  it('is false for the zero time of a job that is not registered', () => {
    expect(hasNextRun('0001-01-01T00:00:00Z')).toBe(false)
  })

  it('is false without a value', () => {
    expect(hasNextRun('')).toBe(false)
    expect(hasNextRun(undefined)).toBe(false)
  })

  it('is true for a date', () => {
    expect(hasNextRun('2026-11-16T12:00:00Z')).toBe(true)
  })
})

describe('formatCountdown', () => {
  it('shows seconds', () => {
    expect(formatCountdown(0)).toBe('0s')
    expect(formatCountdown(3000)).toBe('3s')
  })

  it('shows minutes and seconds, but no zero unit', () => {
    expect(formatCountdown(63 * 1000)).toBe('1min 3s')
    expect(formatCountdown(60 * 1000)).toBe('1min 0s')
  })

  it('shows hours', () => {
    expect(formatCountdown((3600 + 2 * 60 + 3) * 1000)).toBe('1h 2min 3s')
    expect(formatCountdown(3600 * 1000 + 5000)).toBe('1h 5s')
  })

  it('rounds down to whole seconds', () => {
    expect(formatCountdown(3999)).toBe('3s')
  })
})

describe('jobStateLabel', () => {
  it('labels the states of a job', () => {
    expect(jobStateLabel('scheduled')).toBe('Scheduled')
    expect(jobStateLabel('finished')).toBe('Finished')
    expect(jobStateLabel('cancelled')).toBe('Cancelled')
  })
})

// the jobs of GET /api/jobs
const now = Date.parse('2026-11-16T12:00:00Z')
const inMs = (ms: number) => new Date(now + ms).toISOString()
const formatDate = (date: string) => `date(${date})`

function job(changes: Partial<JobInfo> = {}): JobInfo {
  return {
    id: 'a-0', name: 'sync', schedule: '1m', maxRuns: -1, runs: 1, state: 'scheduled', nextRun: inMs(60_000),
    tags: { name: 'sync', file: 'orders.ts', fileKey: 'a' }, ...changes,
  }
}

function lastRun(status: JobLastRun['status']): JobLastRun {
  return { eventId: 'e1', time: inMs(-1000), duration: 12, status }
}

describe('failed jobs', () => {
  it('fails when the last run failed', () => {
    expect(jobFailed(job({ lastRun: lastRun('error') }))).toBe(true)
  })

  it.each([lastRun('success'), lastRun('warning'), undefined])('does not fail for the last run %j', run => {
    expect(jobFailed(job({ lastRun: run }))).toBe(false)
  })

  it('counts the jobs whose last run failed', () => {
    expect(failedJobCount([job({ lastRun: lastRun('error') }), job(), job({ lastRun: lastRun('error') }), job({ lastRun: lastRun('warning') })])).toBe(2)
  })
})

describe('filterJobs', () => {
  const sync = job({ id: 'a-0', name: 'order-sync', tags: { name: 'order-sync', file: 'orders.ts' }, lastRun: lastRun('error') })
  const cleanup = job({ id: 'b-0', name: 'cleanup', tags: { name: 'cleanup', file: 'maintenance.ts' }, lastRun: lastRun('success') })
  const jobs = [sync, cleanup]

  it('keeps all jobs without a filter', () => {
    expect(filterJobs(jobs, { text: '', onlyFailed: false })).toEqual(jobs)
  })

  it('matches the name, not case sensitive', () => {
    expect(filterJobs(jobs, { text: 'SYNC', onlyFailed: false })).toEqual([sync])
  })

  it('matches the script file', () => {
    expect(filterJobs(jobs, { text: 'maintenance', onlyFailed: false })).toEqual([cleanup])
  })

  it('does not match over the border of name and file', () => {
    expect(filterJobs(jobs, { text: 'sync orders', onlyFailed: false })).toEqual([])
  })

  it('keeps only the jobs whose last run failed', () => {
    expect(filterJobs(jobs, { text: '', onlyFailed: true })).toEqual([sync])
  })

  it('combines text and Only failed', () => {
    expect(filterJobs(jobs, { text: 'clean', onlyFailed: true })).toEqual([])
  })

  it('ignores the surrounding spaces of the text', () => {
    expect(filterJobs(jobs, { text: ' sync ', onlyFailed: false })).toEqual([sync])
  })
})

describe('nextRuns', () => {
  it('sorts the scheduled jobs by time of the next run and takes five', () => {
    const jobs = [60, 10, 50, 20, 40, 30, 5].map(minutes => job({ id: `j${minutes}`, nextRun: inMs(minutes * 60_000) }))

    expect(nextRuns(jobs).map(j => j.id)).toEqual(['j5', 'j10', 'j20', 'j30', 'j40'])
  })

  it('leaves out jobs that finished, were cancelled or have no next run', () => {
    const jobs = [
      job({ id: 'finished', state: 'finished', nextRun: undefined }),
      job({ id: 'cancelled', state: 'cancelled', nextRun: undefined }),
      job({ id: 'zero', nextRun: '0001-01-01T00:00:00Z' }),
      job({ id: 'ok' }),
    ]

    expect(nextRuns(jobs).map(j => j.id)).toEqual(['ok'])
  })

  it('keeps a job whose run is due', () => {
    expect(nextRuns([job({ id: 'due', nextRun: inMs(-1000) })]).map(j => j.id)).toEqual(['due'])
  })

  it('does not change the order of the list', () => {
    const jobs = [job({ id: 'b', nextRun: inMs(2000) }), job({ id: 'a', nextRun: inMs(1000) })]
    nextRuns(jobs)
    expect(jobs.map(j => j.id)).toEqual(['b', 'a'])
  })
})

describe('scheduleLabel', () => {
  it('is an interval for a duration', () => {
    expect(scheduleLabel('1m')).toBe('every 1m')
  })

  it('is a cron expression for a schedule with spaces', () => {
    expect(scheduleLabel('0 2 * * *')).toBe('cron 0 2 * * *')
  })
})

describe('nextRunText', () => {
  it('counts down to the next run', () => {
    expect(nextRunText(job({ nextRun: inMs(177_000) }), now)).toBe('in 2min 57s')
    expect(nextRunText(job({ nextRun: inMs(3_723_000) }), now)).toBe('in 1h 2min 3s')
  })

  it('never shows 0s before the run is due', () => {
    expect(nextRunText(job({ nextRun: inMs(400) }), now)).toBe('in 1s')
  })

  it('is due once the time has come, until new data arrives', () => {
    expect(nextRunText(job({ nextRun: inMs(0) }), now)).toBe('due')
    expect(nextRunText(job({ nextRun: inMs(-5000) }), now)).toBe('due')
  })

  it('is the state of a job that finished or was cancelled', () => {
    expect(nextRunText(job({ state: 'finished', nextRun: undefined }), now)).toBe('Finished')
    expect(nextRunText(job({ state: 'cancelled', nextRun: undefined }), now)).toBe('Cancelled')
  })

  it('is the state if a scheduled job has no next run', () => {
    expect(nextRunText(job({ nextRun: undefined }), now)).toBe('Scheduled')
    expect(nextRunText(job({ nextRun: '0001-01-01T00:00:00Z' }), now)).toBe('Scheduled')
  })
})

describe('jobFacts', () => {
  it('has schedule, next run with countdown, runs, script and no own tags', () => {
    expect(jobFacts(job({ schedule: '1m', runs: 3, nextRun: inMs(60_000) }), now, formatDate)).toEqual({
      schedule: 'every 1m',
      nextRun: `date(${inMs(60_000)}) (in 1min 0s)`,
      runs: '3',
      script: 'orders.ts',
      tags: [],
    })
  })

  it('shows the limit of runs', () => {
    expect(jobFacts(job({ runs: 3, maxRuns: 10 }), now, formatDate).runs).toBe('3 / 10')
  })

  it('has the tags that the script set, not the ones Mokapi sets', () => {
    const tags = { name: 'cleanup', file: 'every.js', fileKey: 'k', team: 'platform', env: 'test' }

    expect(jobFacts(job({ tags }), now, formatDate).tags).toEqual([{ name: 'team', value: 'platform' }, { name: 'env', value: 'test' }])
  })

  it('shows a due run as due', () => {
    expect(jobFacts(job({ nextRun: inMs(-1000) }), now, formatDate).nextRun).toBe(`date(${inMs(-1000)}) (due)`)
  })

  it('shows the state instead of a next run', () => {
    expect(jobFacts(job({ state: 'finished', nextRun: undefined }), now, formatDate).nextRun).toBe('Finished')
    expect(jobFacts(job({ state: 'cancelled', nextRun: undefined }), now, formatDate).nextRun).toBe('Cancelled')
  })

  it('has no script for a job without the tag', () => {
    expect(jobFacts(job({ tags: { name: 'x' } }), now, formatDate).script).toBeUndefined()
  })
})

describe('jobStateNote', () => {
  it('explains a finished job with its limit', () => {
    expect(jobStateNote(job({ state: 'finished', maxRuns: 10 }))).toBe('All 10 runs are done (times: 10). It starts again when the script is reloaded.')
  })

  it('explains a finished job without a limit', () => {
    expect(jobStateNote(job({ state: 'finished', maxRuns: -1 }))).toBe('The job is finished. It starts again when the script is reloaded.')
  })

  it('explains a cancelled job', () => {
    expect(jobStateNote(job({ state: 'cancelled' }))).toBe('The job was cancelled. It starts again when the script is reloaded.')
  })

  it('has nothing to say about a scheduled job', () => {
    expect(jobStateNote(job())).toBeUndefined()
  })
})

describe('not run yet', () => {
  it('is a job without a run and without a kept run', () => {
    expect(notRunYet(job({ runs: 0 }), 0)).toBe(true)
  })

  it('is not, if a run from before a reload is kept', () => {
    expect(notRunYet(job({ runs: 0 }), 3)).toBe(false)
  })

  it('is not, if the job has run', () => {
    expect(notRunYet(job({ runs: 2 }), 0)).toBe(false)
  })

  it('names the time of the first run', () => {
    expect(notRunYetText(job({ runs: 0, nextRun: inMs(60_000) }), formatDate)).toBe(`Not run yet. The first run starts at date(${inMs(60_000)}).`)
  })

  it('names no time without a next run', () => {
    expect(notRunYetText(job({ runs: 0, state: 'cancelled', nextRun: undefined }), formatDate)).toBe('Not run yet.')
  })
})

// the run events of the log
function run(changes: { id?: string, runs?: number, maxRuns?: number, error?: string, logs?: { level: string, message: string }[] | null, time?: string } = {}): ServiceEvent {
  const { id = 'r1', time = inMs(-60_000), error, ...data } = changes
  return {
    id, time, traits: { namespace: 'job', name: 'sync', jobId: 'a-0' },
    ...(error ? { failure: { status: 'Error', reason: error } } : {}),
    data: { schedule: '1m', maxRuns: -1, runs: 1, nextRun: '', duration: 12, tags: { name: 'sync' }, logs: [], ...data, ...(error ? { error: { message: error } } : {}) },
  } as ServiceEvent
}

describe('runTitle', () => {
  it('is the number of the run', () => {
    expect(runTitle(run({ runs: 3 }).data as JobExecution)).toBe('Run 3')
  })

  it('shows the limit', () => {
    expect(runTitle(run({ runs: 3, maxRuns: 10 }).data as JobExecution)).toBe('Run 3 / 10')
  })
})

describe('runSummary, the second line of a run', () => {
  it('is the error of a run that threw', () => {
    expect(runSummary(run({ error: 'connection refused', logs: [{ level: 'info', message: 'started' }] }))).toEqual({ tone: 'error', text: 'connection refused' })
  })

  it('is the first console.error of a run that failed without an exception', () => {
    const logs = [{ level: 'info', message: 'started' }, { level: 'error', message: 'no stock' }, { level: 'error', message: 'giving up' }]

    expect(runSummary(run({ logs }))).toEqual({ tone: 'error', text: 'no stock' })
  })

  it('is the first warning of a run with a warning', () => {
    const logs = [{ level: 'info', message: 'fetching' }, { level: 'warn', message: 'order 1038 has no customer' }, { level: 'warn', message: 'second' }]

    expect(runSummary(run({ logs }))).toEqual({ tone: 'warning', text: 'order 1038 has no customer' })
  })

  it('is the last log message of a run without a problem', () => {
    const logs = [{ level: 'info', message: 'first' }, { level: 'debug', message: 'last' }]

    expect(runSummary(run({ logs }))).toEqual({ tone: 'log', text: 'last' })
  })

  it.each([[[]], [null]])('says no logs for a run with logs %j', logs => {
    expect(runSummary(run({ logs }))).toEqual({ tone: 'none', text: 'no logs' })
  })

  it('says the error before the logs of a run that has no logs', () => {
    expect(runSummary(run({ error: 'boom', logs: null }))).toEqual({ tone: 'error', text: 'boom' })
  })
})

describe('runBars', () => {
  // newest first, as the log delivers them
  const newestFirst = (count: number, mark: (index: number) => Partial<Parameters<typeof run>[0]> = () => ({})) =>
    Array.from({ length: count }, (_, i) => run({ id: `r${count - i}`, runs: count - i, time: inMs(-i * 60_000), ...mark(i) }))

  it('has none for fewer than two runs', () => {
    expect(runBars([], formatDate)).toBeUndefined()
    expect(runBars(newestFirst(1), formatDate)).toBeUndefined()
  })

  it('shows the newest run on the right', () => {
    const bars = runBars(newestFirst(3), formatDate)!

    expect(bars.bars.map(bar => bar.id)).toEqual(['r1', 'r2', 'r3'])
  })

  it('shows the last 25 runs', () => {
    const bars = runBars(newestFirst(30), formatDate)!

    expect(bars.bars).toHaveLength(25)
    expect(bars.bars[24].id).toBe('r30')
    expect(bars.bars[0].id).toBe('r6')
  })

  it('has a height for what the color says', () => {
    const bars = runBars([
      run({ id: 'ok' }),
      run({ id: 'warn', logs: [{ level: 'warn', message: 'careful' }] }),
      run({ id: 'bad', error: 'boom' }),
    ], formatDate)!

    expect(bars.bars.map(bar => [bar.id, bar.status, bar.height])).toEqual([
      ['bad', 'Error', 'full'],
      ['warn', 'Warning', 'medium'],
      ['ok', 'Success', 'low'],
    ])
  })

  it('has time, status and reason in the tooltip', () => {
    const time = inMs(-1000)
    const bars = runBars([run({ id: 'bad', time, error: 'boom' }), run({ id: 'ok', time, logs: [{ level: 'info', message: 'done' }] })], formatDate)!

    expect(bars.bars.map(bar => bar.tooltip)).toEqual([`date(${time}) Success`, `date(${time}) Error: boom`])
  })

  it('has the reason of a warning in the tooltip', () => {
    const time = inMs(-1000)
    const bars = runBars([run({ time }), run({ time, logs: [{ level: 'warn', message: 'careful' }] })], formatDate)!

    expect(bars.bars[0].tooltip).toBe(`date(${time}) Warning: careful`)
  })

  it('says for screen readers how many of the shown runs failed', () => {
    const bars = runBars(newestFirst(4, i => i === 0 || i === 2 ? { error: 'boom' } : {}), formatDate)!

    expect(bars.label).toBe('2 of the last 4 runs failed')
  })

  it('says that the newest run is on the right', () => {
    expect(runBars(newestFirst(25), formatDate)!.note).toBe('Last 25 runs, newest on the right')
    expect(runBars(newestFirst(2), formatDate)!.note).toBe('Last 2 runs, newest on the right')
  })

  it('counts a run with console.error as failed', () => {
    const bars = runBars([run({ logs: [{ level: 'error', message: 'x' }] }), run()], formatDate)!

    expect(bars.label).toBe('1 of the last 2 runs failed')
    expect(bars.bars[1].height).toBe('full')
  })
})

describe('olderRunsGone', () => {
  const events = (...runs: number[]) => runs.map(n => run({ id: `r${n}`, runs: n }))
  const shown = { onlyFailed: false, paused: false }

  it('is true if the newest run has a higher number than the runs the store holds', () => {
    expect(olderRunsGone(events(104, 103, 102), 100, shown)).toBe(true)
  })

  it('is false while all runs are kept', () => {
    expect(olderRunsGone(events(3, 2, 1), 3, shown)).toBe(false)
  })

  it('takes the newest run of the answer, wherever it stands', () => {
    expect(olderRunsGone(events(2, 3, 4), 3, shown)).toBe(true)
  })

  it('is false without runs', () => {
    expect(olderRunsGone([], 0, shown)).toBe(false)
  })

  it('is false with Only failed, the total counts only failed runs then', () => {
    expect(olderRunsGone(events(104), 1, { onlyFailed: true, paused: false })).toBe(false)
  })

  it('is false while paused', () => {
    expect(olderRunsGone(events(104), 100, { onlyFailed: false, paused: true })).toBe(false)
  })
})

describe('pageOfBar, the page of the log that holds the run of a bar', () => {
  // the oldest first, as the bars are: r1 is the oldest, r6 the newest
  const bars = (...failedRuns: number[]) => runBars(
    Array.from({ length: 6 }, (_, i) => run({ id: `r${6 - i}`, runs: 6 - i, ...(failedRuns.includes(6 - i) && { error: 'boom' }) })),
    () => '',
  )!.bars

  it('is the first page for the newest run', () => {
    expect(pageOfBar(bars(), 'r6', { onlyFailed: false, size: 25 })).toBe(1)
  })

  it('counts the runs that are newer, as many as a page holds', () => {
    expect(pageOfBar(bars(), 'r4', { onlyFailed: false, size: 2 })).toBe(2)
    expect(pageOfBar(bars(), 'r5', { onlyFailed: false, size: 2 })).toBe(1)
    expect(pageOfBar(bars(), 'r1', { onlyFailed: false, size: 2 })).toBe(3)
  })

  it('counts only the failed runs with Only failed', () => {
    expect(pageOfBar(bars(6, 5, 3, 1), 'r1', { onlyFailed: true, size: 2 })).toBe(2)
    expect(pageOfBar(bars(6, 5, 3, 1), 'r3', { onlyFailed: true, size: 2 })).toBe(2)
    expect(pageOfBar(bars(6, 5, 3, 1), 'r5', { onlyFailed: true, size: 2 })).toBe(1)
  })

  it('is the first page for a run that is not among the bars', () => {
    expect(pageOfBar(bars(), 'gone', { onlyFailed: false, size: 2 })).toBe(1)
  })
})
