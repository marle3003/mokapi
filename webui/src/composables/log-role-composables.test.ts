import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, type VNode } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createRouter, createWebHistory, type Router } from 'vue-router'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: ref({
      getEvents: () => ({ data: ref({ items: [{ id: 'a' }], total: 80 }), isLoading: ref(false), close: vi.fn() }),
      getServices: () => ({ services: ref([]), isLoading: ref(false), close: vi.fn() }),
    }),
    getMode: () => 'live',
  }),
}))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

import * as kafkaMessageFilter from './kafka-message-filter'
import { provideLogRole } from './log-role'
import { useHttpRequestLog } from './use-http-request-log'
import { useJobLog } from './use-job-log'
import { useLdapRequestLog } from './use-ldap-request-log'
import { useMailLog } from './use-mail-log'
import { useMessageLog } from './use-message-log'

// Every log that the frame of a service shows as the log of an entry passes the page of its paging on with a click.
describe('a log that only opens', () => {
  let wrapper: VueWrapper
  let router: Router

  const logs: Record<string, () => { onRowClick: (e: MouseEvent, id: string) => unknown, paging: { current: number } }> = {
    'HTTP requests': () => useHttpRequestLog({ serviceName: 'Petstore' }, ref(null), { storageKey: 'k', http: {} }),
    'messages': () => useMessageLog('kafka', { service: { name: 'Orders' } }, kafkaMessageFilter, ref(null)),
    'mails': () => useMailLog({ service: { name: 'Mail' } }, ref(null)),
    'job runs': () => useJobLog(ref(null)),
    'LDAP requests': () => useLdapRequestLog({ service: { name: 'Directory' } }, ref(null)),
  }

  afterEach(() => wrapper.unmount())

  it.each(Object.keys(logs))('passes the page of the %s with the click', async (name) => {
    window.history.replaceState(null, '', '/')
    router = createRouter({ history: createWebHistory(), routes: [{ path: '/', component: { template: '<div/>' } }] })
    await router.push('/')
    let log!: ReturnType<(typeof logs)[string]>
    const Log = defineComponent({
      setup() {
        log = logs[name]()
        return (): VNode | null => null
      },
    })
    wrapper = mount(defineComponent({
      setup() {
        provideLogRole('opener')
        return () => h(Log)
      },
    }), { global: { plugins: [router] } })
    log.paging.current = 3

    await log.onRowClick(new MouseEvent('click'), 'a')

    expect(router.options.history.state).toMatchObject({ logPage: 3 })
  })
})
