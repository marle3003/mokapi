import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'

vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(1) }) }))
vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ref(name) }))

import { provideLogRole, type LogRole } from './log-role'
import { useServiceLog, type LogEntry } from './use-service-log'

describe('useServiceLog', () => {
  let wrapper: VueWrapper

  async function mountWith(role: LogRole | undefined, entry?: () => LogEntry | undefined) {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }] })
    await router.push('/?refresh=5')
    let log!: ReturnType<typeof useServiceLog>
    const Log = defineComponent({
      setup() {
        log = useServiceLog({ type: 'kafka', serviceName: () => 'Kafka World', tab: 'messages', pageRoute: 'kafkaServiceLog', entry, back: 'Messages' })
        return () => null
      },
    })
    wrapper = mount(defineComponent({
      setup() {
        provideLogRole(role)
        return () => h(Log)
      },
    }), { global: { plugins: [router] } })
    return log
  }

  const topic = () => ({ chip: 'Topic: orders', name: 'orders' })

  afterEach(() => wrapper.unmount())

  describe('as the log on the left of a service', () => {
    it('shows the entry as a chip and leads back to it', async () => {
      const log = await mountWith('owner', topic)

      expect(log.entry.value).toBe('Topic: orders')
      expect(log.back.value).toBe('orders')
    })

    it('leads back to the log only where there is room for one side, if no entry filters the log', async () => {
      const log = await mountWith('owner', () => undefined)

      expect(log.entry.value).toBeUndefined()
      expect(log.back.value).toBe('Messages')
      expect(log.backNarrowOnly.value).toBe(true)
    })

    it('leads back to the entry in every width', async () => {
      const log = await mountWith('owner', topic)

      expect(log.backNarrowOnly.value).toBe(false)
    })

    it('opens the page of the log of the service and can remove the entry', async () => {
      const log = await mountWith('owner', topic)

      expect(log.openAsTab.value).toEqual({ name: 'kafkaServiceLog', params: { service: 'Kafka World' }, query: { refresh: '5' } })
      expect(log.removeEntry).toBeTypeOf('function')
    })

    it('has no chip and no way to remove it for a log without entries', async () => {
      const log = await mountWith('owner')

      expect(log.entry.value).toBeUndefined()
      expect(log.removeEntry).toBeUndefined()
      expect(log.back.value).toBe('Messages')
    })
  })

  it.each(['opener', undefined] as const)('leaves the chip and Open as tab to the owner: a log with the role %s has none', async (role) => {
    const log = await mountWith(role, topic)

    expect(log.entry.value).toBeUndefined()
    expect(log.openAsTab.value).toBeUndefined()
    expect(log.back.value).toBe('Messages')
    expect(log.backNarrowOnly.value).toBe(false)
  })
})
