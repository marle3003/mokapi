import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import {
  memoryCaseNames,
  searchIndexCaseNames,
  startupCaseNames,
  systemConfig as mockConfig,
  systemMemory as mockMemory,
  type MemoryCase,
  type SearchIndexCase,
  type StartupCase,
} from '../../e2e/mocks/system'
import { json, mountWithRoutes, stubFetch, viewlessRoutes } from './dashboard-api'

// The answers of the mock dashboard API for the System view (e2e/mocks/system.ts) for component tests. A test picks a case by its name
// (`memoryCaseNames`, `searchIndexCaseNames`, `startupCaseNames`) or gives the answer itself.
export { memoryCaseNames, searchIndexCaseNames, startupCaseNames }
export type { MemoryCase, SearchIndexCase, StartupCase }

// The mock is plain data without the types of the dashboard (Mokapi runs it), so the kinds and states are text there.
export const systemMemory = (memoryCase?: MemoryCase, indexCase?: SearchIndexCase) => mockMemory(memoryCase, indexCase) as SystemMemory
export const systemConfig = (startupCase?: StartupCase) => mockConfig(startupCase) as StartupReport

// ---------------------------------------------------------------------------------------------------------------------
// Small answers of the memory that a test writes itself, where the numbers have to be easy to read

export const KB = 1024
export const MB = KB * KB
export const GB = MB * KB

// A store with the size of one event, so `store(10, 4)` has 4 events of 10 bytes each.
export const store = (eventBytes: number, events: number, max = 100, kind: EventStoreUsage['kind'] = 'path', name = '/x'): EventStoreUsage =>
  ({ kind, name, events, max, bytes: eventBytes * events })

// The events of an API that belong to no path, topic or job, and the ones of the log: a store without a name
export const unnamedStore = (eventBytes: number, events: number, max = 100): EventStoreUsage =>
  ({ kind: 'none', events, max, bytes: eventBytes * events })

export const size = (n = 100, entry: SizeFrom['entry'] = 'default'): EventStoreSize => ({ size: n, sizeFrom: { entry } })

export const api = (type: string, name: string, stores: EventStoreUsage[], own?: number): EventStoreGroup =>
  ({ type, name, ...size(own ?? 100, own ? 'api' : 'default'), ...(type === 'http' ? { streamSize: 1000 } : {}), stores })

export const without = (type: string, stores: EventStoreUsage[], name?: string): EventStoreGroup => ({ type, ...(name ? { name } : {}), ...size(), stores })

export const memory = (groups: EventStoreGroup[], heap = 1 * GB, container?: ContainerMemory): SystemMemory => ({
  go: { heap, system: heap + 50 * MB },
  ...(container ? { container } : {}),
  eventStores: { default: { ...size(), streamSize: 1000 }, groups },
  searchIndex: { state: 'off', inMemory: false },
})

export interface SystemAnswers {
  // the memory with the default of the mock (`warning`), and the state of its search index (`ready`)
  memory?: MemoryCase | SystemMemory
  index?: SearchIndexCase
  startup?: StartupCase | StartupReport
}

// Mokapi started three days before the tests run (the header of the view tells its uptime)
export const startedSecondsAgo = 3 * 24 * 3600

// Like the operations `systemMemory` and `systemConfig` of e2e/mocks/dashboard.ts (the handlers aren't exported). Keep them in line.
export function stubDashboardFetch({ memory = 'warning', index = 'ready', startup = 'values' }: SystemAnswers = {}) {
  stubFetch([], url => {
    switch (url.pathname) {
      case '/api/system/memory':
        return json(typeof memory === 'string' ? systemMemory(memory, index) : memory)
      case '/api/metrics/app':
        return json([{ name: 'app_start_timestamp', value: Math.floor(Date.now() / 1000) - startedSecondsAgo }])
      case '/api/system/config':
        return json(typeof startup === 'string' ? systemConfig(startup) : startup)
      default:
        return undefined
    }
  })
}

// The routes the view links to, as in src/router/index.ts. The segments of a store are one repeatable parameter.
const routes = viewlessRoutes([
  { path: '/system', name: 'system' },
  { path: '/system/startup', name: 'systemStartup' },
  { path: '/system/stores/:store*', name: 'systemStores' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = '/system', attached = false) {
  return mountWithRoutes(routes, component, props, location, attached)
}
