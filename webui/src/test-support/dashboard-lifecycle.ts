import { vi } from 'vitest'

// Fresh module graph per test. Call it in `beforeEach`, import the component under test afterwards
// (it must share the graph), and call `resetDashboard` in `afterEach`. `globals` are stubbed before
// the adapter is imported, for mocks that read them when they are evaluated.
export async function loadDashboard<Api extends { stubDashboardFetch: () => void }>(
  importApi: () => Promise<Api>,
  globals: Record<string, unknown> = {},
) {
  vi.resetModules()
  for (const [name, value] of Object.entries(globals)) {
    vi.stubGlobal(name, value)
  }
  const api = await importApi()
  api.stubDashboardFetch()
  return api
}

export function resetDashboard() {
  vi.unstubAllGlobals()
  localStorage.clear()
}

// The mail mock calls `open` when it is evaluated.
export function loadMailDashboard() {
  return loadDashboard(() => import('./mail-dashboard-api'), { open: () => 'icon' })
}

export function loadLdapDashboard() {
  return loadDashboard(() => import('./ldap-dashboard-api'))
}

export function loadJobDashboard() {
  return loadDashboard(() => import('./job-dashboard-api'))
}

export function loadConfigDashboard() {
  return loadDashboard(() => import('./config-dashboard-api'))
}

export function loadSystemDashboard() {
  return loadDashboard(() => import('./system-dashboard-api'))
}

export function loadPlaygroundDashboard() {
  return loadDashboard(() => import('./playground-dashboard-api'))
}

export function loadKafkaDashboard() {
  return loadDashboard(() => import('./kafka-dashboard-api'))
}

export function loadMqttDashboard() {
  return loadDashboard(() => import('./mqtt-dashboard-api'))
}

export function loadWebsocketDashboard() {
  return loadDashboard(() => import('./websocket-dashboard-api'))
}

export function loadHttpDashboard() {
  return loadDashboard(() => import('./http-dashboard-api'))
}

export function loadTimelineDashboard() {
  return loadDashboard(() => import('./timeline-dashboard-api'))
}

// The mail mock calls `open` when it is evaluated, and the overview mock imports it.
export function loadOverviewDashboard() {
  return loadDashboard(() => import('./overview-dashboard-api'), { open: () => 'icon' })
}

// The mail mock calls `open` when it is evaluated, and the search mock imports it.
export function loadSearchDashboard() {
  return loadDashboard(() => import('./search-dashboard-api'), { open: () => 'icon' })
}
