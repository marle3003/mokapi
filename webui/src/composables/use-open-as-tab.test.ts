import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, type ComputedRef } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type RouteLocationRaw } from 'vue-router'

vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ref(name) }))

import { provideLogRole, type LogRole } from './log-role'
import { useOpenAsTab } from './use-open-as-tab'

describe('useOpenAsTab', () => {
  let wrapper: VueWrapper

  async function mountWith(role: LogRole | undefined, serviceName: string | undefined, url = '/') {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }] })
    await router.push(url)
    let target!: ComputedRef<RouteLocationRaw | undefined>
    const Log = defineComponent({
      setup() {
        target = useOpenAsTab('kafkaServiceLog', () => serviceName)
        return () => null
      },
    })
    wrapper = mount(defineComponent({
      setup() {
        provideLogRole(role)
        return () => h(Log)
      },
    }), { global: { plugins: [router] } })
    return target
  }

  afterEach(() => wrapper.unmount())

  it('leads to the log page of the service, with the refresh interval of the address', async () => {
    const target = await mountWith('owner', 'Kafka World', '/?refresh=5')

    expect(target.value).toEqual({ name: 'kafkaServiceLog', params: { service: 'Kafka World' }, query: { refresh: '5' } })
  })

  it.each(['opener', undefined] as const)('is not offered to a log with the role %s', async (role) => {
    const target = await mountWith(role, 'Kafka World')

    expect(target.value).toBeUndefined()
  })

  it('is not offered for the log of all services', async () => {
    const target = await mountWith('owner', undefined)

    expect(target.value).toBeUndefined()
  })
})
