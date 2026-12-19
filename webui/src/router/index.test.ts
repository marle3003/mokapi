import { beforeEach, describe, expect, it } from 'vitest'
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
