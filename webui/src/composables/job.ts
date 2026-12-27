export type JobStatus = 'Success' | 'Warning' | 'Error'

// The status of a run: an error of the job or a log with the level error is an Error, a log with the
// level warn a Warning. The backend sends `logs: null` for a run without logs.
export function jobStatus(data: JobExecution): JobStatus {
    const levels = (data.logs ?? []).map(log => log.level)
    if (data.error || levels.includes('error')) {
        return 'Error'
    }
    return levels.includes('warn') ? 'Warning' : 'Success'
}

export type JobsTab = 'tab-jobs' | 'tab-runs'

// `3 / 10` for a job with a limit, else the runs only (the backend sends -1 or 0 for unlimited).
export function runsLabel(runs: number, maxRuns: number | undefined): string {
    return maxRuns !== undefined && maxRuns > 0 ? `${runs} / ${maxRuns}` : `${runs}`
}

// A job that is not registered anymore has the zero time of Go (year 1) as its next run.
export function hasNextRun(nextRun: string | undefined): boolean {
    return !!nextRun && new Date(nextRun).getUTCFullYear() > 1
}

// `1h 2min 3s`: units without a value are left out, except the seconds.
export function formatCountdown(ms: number): string {
    const totalSeconds = Math.floor(ms / 1000)
    const hours = Math.floor(totalSeconds / 3600)
    const minutes = Math.floor(totalSeconds / 60) % 60
    const seconds = totalSeconds % 60
    return [hours > 0 ? `${hours}h` : '', minutes > 0 ? `${minutes}min` : '', `${seconds}s`]
        .filter(Boolean)
        .join(' ')
}

// The state of a job in `GET /api/jobs` as shown in the overview.
export function jobStateLabel(state: JobInfo['state']): string {
    return { scheduled: 'Scheduled', finished: 'Finished', cancelled: 'Cancelled' }[state]
}

// What the Jobs page shows of the registered jobs (`GET /api/jobs`) and of their runs (the events of the namespace `job`).

export const nextRunsSize = 5
export const runBarsSize = 25

// The tags that Mokapi sets on every job, the others come from the script.
const systemTags = ['name', 'file', 'fileKey']

export function jobFailed(job: JobInfo): boolean {
    return job.lastRun?.status === 'error'
}

export function failedJobCount(jobs: JobInfo[]): number {
    return jobs.filter(jobFailed).length
}

// The text filter of the list looks at the name and the script file.
export function filterJobs(jobs: JobInfo[], { text, onlyFailed }: { text: string, onlyFailed: boolean }): JobInfo[] {
    const needle = text.trim().toLowerCase()
    const matches = (value: string | undefined) => value?.toLowerCase().includes(needle) ?? false
    return jobs.filter(job => (!needle || matches(job.name) || matches(job.tags.file)) && (!onlyFailed || jobFailed(job)))
}

// The jobs that run next, the soonest first. A finished or cancelled job has no next run.
export function nextRuns(jobs: JobInfo[], size = nextRunsSize): JobInfo[] {
    return jobs
        .filter(job => job.state === 'scheduled' && hasNextRun(job.nextRun))
        .sort((a, b) => Date.parse(a.nextRun!) - Date.parse(b.nextRun!))
        .slice(0, size)
}

// A schedule with spaces is a cron expression, otherwise it is an interval.
export function scheduleLabel(schedule: string): string {
    return /\s/.test(schedule) ? `cron ${schedule}` : `every ${schedule}`
}

// The countdown to the next run (`in 2min 57s`), `due` while the time has come but no new data arrived, and the state of
// a job that has no next run (`Finished`, `Cancelled`). Whole seconds round up, so a run that is not due never shows `0s`.
export function nextRunText(job: JobInfo, now: number): string {
    if (job.state !== 'scheduled' || !hasNextRun(job.nextRun)) {
        return jobStateLabel(job.state)
    }
    const remaining = Date.parse(job.nextRun!) - now
    return remaining > 0 ? `in ${formatCountdown(Math.ceil(remaining / 1000) * 1000)}` : 'due'
}

export interface JobFacts {
    schedule: string
    nextRun: string
    runs: string
    // the script file, none for a job without the tag
    script?: string
    // the tags of the script
    tags: { name: string, value: string }[]
}

export function jobFacts(job: JobInfo, now: number, formatDate: (date: string) => string): JobFacts {
    const countdown = nextRunText(job, now)
    return {
        schedule: scheduleLabel(job.schedule),
        nextRun: job.state === 'scheduled' && hasNextRun(job.nextRun) ? `${formatDate(job.nextRun!)} (${countdown})` : countdown,
        runs: runsLabel(job.runs, job.maxRuns),
        script: job.tags.file,
        tags: Object.entries(job.tags).filter(([name]) => !systemTags.includes(name)).map(([name, value]) => ({ name, value })),
    }
}

// Why a finished or cancelled job doesn't run anymore. No script can cancel a job today, but the state exists.
export function jobStateNote(job: JobInfo): string | undefined {
    const restart = 'It starts again when the script is reloaded.'
    if (job.state === 'cancelled') {
        return `The job was cancelled. ${restart}`
    }
    if (job.state === 'finished') {
        return job.maxRuns > 0 ? `All ${job.maxRuns} runs are done (times: ${job.maxRuns}). ${restart}` : `The job is finished. ${restart}`
    }
    return undefined
}

// `keptRuns` are the runs of the job that the event store still holds, also those from before a reload.
export function notRunYet(job: JobInfo, keptRuns: number): boolean {
    return job.runs === 0 && keptRuns === 0
}

export function notRunYetText(job: JobInfo, formatDate: (date: string) => string): string {
    return hasNextRun(job.nextRun) ? `Not run yet. The first run starts at ${formatDate(job.nextRun!)}.` : 'Not run yet.'
}

// `Run 3 / 10`
export function runTitle(data: JobExecution): string {
    return `Run ${runsLabel(data.runs, data.maxRuns)}`
}

// `none` is a run without logs, `log` the last message of a run without a problem.
export interface RunSummary {
    tone: 'error' | 'warning' | 'log' | 'none'
    text: string
}

function firstLog(data: JobExecution, level: string): string | undefined {
    return (data.logs ?? []).find(log => log.level === level)?.message
}

// The second line of a run: why it failed, why it has a warning, otherwise what it logged last. A run that failed
// without an exception (only `console.error`) says its first error message.
export function runSummary(event: ServiceEvent): RunSummary {
    const data = event.data as JobExecution
    const reason = data.error?.message ?? firstLog(data, 'error')
    if (jobStatus(data) === 'Error' && reason) {
        return { tone: 'error', text: reason }
    }
    const warning = firstLog(data, 'warn')
    if (warning) {
        return { tone: 'warning', text: warning }
    }
    const logs = data.logs ?? []
    return logs.length > 0 ? { tone: 'log', text: logs[logs.length - 1].message } : { tone: 'none', text: 'no logs' }
}

export interface RunBar {
    // the id of the run, a click opens it
    id: string
    status: JobStatus
    // repeats what the color says
    height: 'low' | 'medium' | 'full'
    tooltip: string
}

export interface RunBars {
    // the oldest run first, the newest on the right
    bars: RunBar[]
    // for screen readers, the bars are one image
    label: string
    note: string
}

const barHeights: Record<JobStatus, RunBar['height']> = { Success: 'low', Warning: 'medium', Error: 'full' }

// One bar per run of the job, `events` are the newest first. Fewer than two runs show no bars.
export function runBars(events: ServiceEvent[], formatDate: (date: string) => string): RunBars | undefined {
    const shown = events.slice(0, runBarsSize).reverse()
    if (shown.length < 2) {
        return undefined
    }
    const bars = shown.map(event => {
        const status = jobStatus(event.data as JobExecution)
        const { tone, text } = runSummary(event)
        const reason = tone === 'error' || tone === 'warning' ? `: ${text}` : ''
        return { id: event.id, status, height: barHeights[status], tooltip: `${formatDate(event.time)} ${status}${reason}` }
    })
    const failed = bars.filter(bar => bar.status === 'Error').length
    return { bars, label: `${failed} of the last ${bars.length} runs failed`, note: `Last ${bars.length} runs, newest on the right` }
}

// The store keeps a number of runs per job. The newest run has a higher number than all runs of the answer if it dropped
// older ones. With Only failed the total counts only failed runs and while paused the answer stands still, so it can't tell.
export function olderRunsGone(events: ServiceEvent[], total: number, { onlyFailed, paused }: { onlyFailed: boolean, paused: boolean }): boolean {
    if (onlyFailed || paused || events.length === 0) {
        return false
    }
    return Math.max(...events.map(event => (event.data as JobExecution).runs)) > total
}

// The page of the log that holds the run of a bar. The log lists the newest run first, with Only failed only the runs that failed.
// `bars` are the oldest first and `size` is the page size of the log. A run that isn't there is on the first page.
export function pageOfBar(bars: RunBar[], id: string, { onlyFailed, size }: { onlyFailed: boolean, size: number }): number {
    const listed = bars.filter(bar => !onlyFailed || bar.status === 'Error').reverse()
    const position = listed.findIndex(bar => bar.id === id)
    return position < 0 ? 1 : Math.floor(position / size) + 1
}
