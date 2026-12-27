import { beforeEach, describe, expect, it } from 'vitest'
import { tabTitle } from '@/composables/dashboard-tabs'
import { routeTitle } from '@/composables/route-title'
import router from './index'

describe('route /compare/:tool', () => {
  // beforeEnter does not run when only the param of the current route changes
  beforeEach(() => router.push('/compare'))

  it('opens the comparison of a known tool', async () => {
    await router.push('/compare/wiremock')

    expect(router.currentRoute.value.name).toBe('compare-tool')
    expect(router.currentRoute.value.params.tool).toBe('wiremock')
  })

  it('shows not-found for an unknown tool', async () => {
    await router.push('/compare/foo')

    expect(router.currentRoute.value.name).toBe('not-found')
    expect(router.currentRoute.value.params.pathMatch).toEqual(['compare', 'foo'])
  })
})

describe('auto refresh in the dashboard', () => {
  beforeEach(() => router.push('/compare'))

  // the search changes its text and its chips with the query of its own address, which has no refresh
  it('keeps ?refresh when only the query of the search changes', async () => {
    await router.push('/dashboard/search?q=pet&refresh=1')

    await router.push({ path: '/dashboard/search', query: { q: 'findByStatus' } })
    expect(router.currentRoute.value.query).toEqual({ q: 'findByStatus', refresh: '1' })

    await router.push({ path: '/dashboard/search', query: { q: 'findByStatus', group: 'recorded' } })
    expect(router.currentRoute.value.query).toEqual({ q: 'findByStatus', group: 'recorded', refresh: '1' })
  })
})

// Docs, bookmarks and the Storybook addon link to the form without /paths (see "HTTP dashboard routes")
describe('the old address of an HTTP operation', () => {
  beforeEach(() => router.push('/compare'))

  it('leads to the path below /paths with the method in the endpoint, query and hash stay', async () => {
    await router.push('/dashboard/http/services/Books%20API/books/get?request=dd000008#tab-requests')

    const route = router.currentRoute.value
    expect(route.name).toBe('httpEndpoint')
    expect(route.params).toEqual({ service: 'Books API', endpoint: ['books', 'get'] })
    expect(route.fullPath).toBe('/dashboard/http/services/Books%20API/paths/books/get?request=dd000008#tab-requests')
  })
})

describe('the title of a dashboard tab', () => {
  it('names the service and the path of an HTTP endpoint', () => {
    const route = router.resolve('/dashboard/http/services/Swagger%20Petstore/paths/pet')

    expect(tabTitle(routeTitle(route))).toBe('HTTP Endpoint – Swagger Petstore/pet')
  })
})
