import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'

// The dashboard can be hosted under a path prefix (<base href>). A root-absolute href="/docs/..."
// ignores <base>, so docs links must go through sitePath().
const prefix = '/mokapi/dashboard'

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: ref({
      getJobs: () => ({ data: ref([]), isLoading: ref(false), error: ref(null), retry: vi.fn(), close: vi.fn() }),
      getConfigData: () => ({ data: ref(''), error: ref(null), retry: vi.fn(), close: vi.fn() }),
      getConfigDataUrl: () => '',
    }),
  }),
  getRouteName: (name: string) => computed(() => name),
}))
vi.mock('vue-router', () => ({ useRoute: () => ({ hash: '', query: {}, params: {} }) }))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(1) }) }))
vi.mock('@/router', () => ({ useRoute: () => ({ meta: { mode: 'demo' } }), useRouter: () => ({ push: vi.fn() }) }))
vi.mock('@/components/dashboard/SourceView.vue', () => ({ default: { template: '<div />' } }))

import Actions from './Actions.vue'
import ConfigDetail from './configs/ConfigDetail.vue'
import JobsPage from './job/JobsPage.vue'
import HttpExport from './http/export/OpenAPI.vue'
import KafkaExport from './kafka/export/AsyncAPI.vue'
import MqttExport from './mqtt/export/AsyncAPI.vue'
import WebsocketExport from './websocket/export/AsyncAPI.vue'

const stubs = { RouterLink: { template: '<a><slot /></a>' } }
const action = { tags: { event: 'custom' }, parameters: [], duration: 1, logs: [] } as unknown as Action
const exportProps = { serviceName: 'Petstore' }

const components = [
  ['Actions', Actions, { actions: [action] }],
  ['ConfigDetail', ConfigDetail, {
    id: 'c1',
    entries: [{ config: { id: 'c1', url: 'file://a.yml', provider: 'file', time: '2024-01-01T10:00:00Z' }, location: '/', segments: ['a.yml'], path: 'a.yml', name: 'a.yml' }],
  }],
  ['JobsPage', JobsPage, {}],
  ['http export', HttpExport, exportProps],
  ['kafka export', KafkaExport, exportProps],
  ['mqtt export', MqttExport, exportProps],
  ['websocket export', WebsocketExport, exportProps],
] as const

describe('docs links of the dashboard below a path prefix', () => {
  beforeEach(() => {
    document.head.innerHTML = `<base href="${prefix}/">`
    // the frame of the Jobs page shows its content once it has measured the room, which jsdom doesn't have
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 1200)
  })
  afterEach(() => {
    document.head.innerHTML = ''
    vi.restoreAllMocks()
  })

  it.each(components)('%s', async (_name, component, props) => {
    const wrapper = mount(component, { props: props as never, global: { stubs } })
    await flushPromises()

    const docsLinks = wrapper.findAll('a').map((a) => a.attributes('href') ?? '').filter((href) => href.includes('/docs/'))

    expect(docsLinks.length).toBeGreaterThan(0)
    for (const href of docsLinks) {
      expect(href).toMatch(new RegExp(`^${prefix}/docs/`))
    }
  })
})
