import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { configFiles as allFiles } from '../../e2e/mocks/configs'
import { describeConfig } from '../../e2e/mocks/helpers'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes } from './dashboard-api'

// The files of the mock dashboard API for the Configs view (e2e/mocks/configs.ts) for component tests. Without
// `file://foo2.json`: it has no folder, so the common folder of the files would be the root of the file system.
export const configFiles = allFiles.filter(file => file.url !== 'file://foo2.json')

// Like the operations `configs` and `configData` of e2e/mocks/dashboard.ts (the handlers aren't exported). Keep them in line.
export function stubDashboardFetch(files: typeof configFiles = configFiles) {
  stubFetch([], url => {
    if (url.pathname === '/api/configs') {
      return json(files.map(describeConfig))
    }
    const id = url.pathname.match(/^\/api\/configs\/([^/]+)\/data$/)?.[1]
    if (id === undefined) {
      return undefined
    }
    const found = files.find(file => file.id === id)
    return found
      ? Promise.resolve(new Response(found.data, { headers: { 'Content-Disposition': `inline; filename="${found.filename}"` } }))
      : notFound()
  })
}

// The routes the views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/configs', name: 'configs' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = '/configs', attached = false) {
  return mountWithRoutes(routes, component, props, location, attached)
}
