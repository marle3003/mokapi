import type { LocationQuery, LocationQueryRaw, RouteLocationNamedRaw, RouteLocationRaw } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import type { JobsTab } from '@/composables/job'
import { rawId, selectedLogId } from '@/composables/log-selection'
import type { SidesRoute } from '@/composables/service-sides'

// The Jobs page shows jobs on two sides like a service: jobs or runs on the left, the overview, a job or a run on the right.
// `jobSidesOf` tells what the address asks for, the functions below build the links between the states.
//
//   /dashboard/jobs, #tab-jobs        jobs                           overview
//   #tab-runs                         runs of all jobs               overview
//   ?entry=<job>                      jobs                           job
//   ?entry=<job>&job=<run>            runs of the job (chip)         run
//   ?job=<run>                        runs of all jobs               run
//
// `entry` is the id of the job in `GET /api/jobs`, `job` is the id of a run, as it always was.

const jobEntryKey = 'entry'
const runKey = 'job'

export type JobsDetail = 'overview' | 'job' | 'run'

export interface JobSides {
  // the list on the left, a selected run always shows the runs
  tab: JobsTab
  // the id of the selected job
  entry?: string
  // the id of the selected run
  run?: string
  // the job that filters the runs on the left (the chip `Job: <name>`), it only shows on the tab Runs
  chip?: string
  // what the right side shows
  detail: JobsDetail
}

const jobsRoute = 'jobs'

// What a route shows on the Jobs page, none for another route. The full view of a run (`job`) keeps its own page.
export function jobSidesOf(route: SidesRoute): JobSides | undefined {
  const name = typeof route.name === 'string' ? route.name.replace(/-demo$/, '') : undefined
  if (name !== jobsRoute) {
    return undefined
  }
  const query = route.query ?? {}
  const entry = rawId(query, jobEntryKey)
  const run = selectedLogId(query, runKey)
  const tab: JobsTab = run || route.hash === '#tab-runs' ? 'tab-runs' : 'tab-jobs'
  return {
    tab,
    ...(entry ? { entry } : {}),
    ...(run ? { run } : {}),
    ...(entry && tab === 'tab-runs' ? { chip: entry } : {}),
    detail: run ? 'run' : entry ? 'job' : 'overview',
  }
}

// The address of the Jobs page with these parameters. What else is in the query (the refresh interval) stays.
function location(query: LocationQueryRaw, hash: string): RouteLocationRaw {
  return { name: getRouteName(jobsRoute).value, query, hash }
}

function withoutKeys(query: LocationQuery, ...keys: string[]): LocationQueryRaw {
  const rest: LocationQueryRaw = { ...query }
  keys.forEach(key => delete rest[key])
  return rest
}

// The page without a job and a run, what else is in the query stays. A tab of the page leads there.
export function jobsPage(query: LocationQuery): RouteLocationNamedRaw {
  return { name: getRouteName(jobsRoute).value, query: withoutKeys(query, jobEntryKey, runKey) }
}

// A tab of the page (also `← Jobs`, `← Runs`): neither job nor run stay selected.
export function jobsTabLink(tab: JobsTab, query: LocationQuery): RouteLocationRaw {
  return { ...jobsPage(query), hash: `#${tab}` }
}

// A job on the right side. A selected run goes, so this is also `← <job>`.
export function jobLink(jobId: string, query: LocationQuery): RouteLocationRaw {
  return location({ ...withoutKeys(query, jobEntryKey, runKey), [jobEntryKey]: jobId }, '')
}

// A run on the right side and the runs of its job on the left. Without a job the left side shows the runs of all jobs.
export function runLink(runId: string, jobId: string | undefined, query: LocationQuery): RouteLocationRaw {
  const rest = withoutKeys(query, jobEntryKey, runKey)
  return location({ ...rest, ...(jobId ? { [jobEntryKey]: jobId } : {}), [runKey]: runId }, '')
}

// × of the chip: the same page without the job, so a selected run, the tab and the other parameters stay.
export function withoutJobChip(query: LocationQuery, hash: string): RouteLocationRaw {
  return location(withoutKeys(query, jobEntryKey), hash)
}
