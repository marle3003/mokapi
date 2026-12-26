import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ref(name) }))

import { dashboardTabOf } from './dashboard-tabs'
import { useRemoveEntry } from './use-remove-entry'

describe('useRemoveEntry', () => {
  let wrapper: VueWrapper
  let router: Router
  let removeEntry: () => Promise<unknown>

  async function mountAt(url: string, serviceName: string | undefined = 'Pet Store', before?: string) {
    router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/http/services/:service', name: 'httpService', component: { template: '<div/>' } },
        { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint', component: { template: '<div/>' } },
      ],
    })
    await router.push('/http/services/Pet%20Store')
    if (before) {
      await router.push(before)
    }
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        removeEntry = useRemoveEntry('http', () => serviceName, 'requests')
        return () => null
      },
    }), { global: { plugins: [router] } })
  }

  afterEach(() => wrapper.unmount())

  it('leads to the log of the service and keeps the selected request', async () => {
    await mountAt('/http/services/Pet%20Store/paths/pet/post?request=r1')

    await removeEntry()

    expect(router.currentRoute.value.fullPath).toBe('/http/services/Pet%20Store?request=r1#tab-requests')
  })

  it('keeps other parameters of the address', async () => {
    await mountAt('/http/services/Pet%20Store/paths/pet?request=r1&refresh=5')

    await removeEntry()

    expect(router.currentRoute.value.query).toEqual({ request: 'r1', refresh: '5' })
  })

  it('replaces the step: Back leads to the entry, where the request was opened', async () => {
    const entry = '/http/services/Pet%20Store/paths/pet'
    await mountAt(`${entry}?request=r1`, 'Pet Store', entry)

    await removeEntry()
    router.back()
    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(entry))
  })

  it('stays in the dashboard tab, so that no other tab that shows the service takes over', async () => {
    await mountAt('/http/services/Pet%20Store/paths/pet?request=r1')

    await removeEntry()

    expect(dashboardTabOf(router.options.history.state)).toBe(7)
  })
})
