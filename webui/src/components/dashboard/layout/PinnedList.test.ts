import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'

// PinnedList asks useTabs() for the label of a path, which needs the router and all views
vi.mock('@/composables/use-tabs', () => ({
  useTabs: () => ({
    describe: (path: string) => {
      if (path.endsWith('/webhooks/newPet/post')) {
        return { label: 'newPet', title: 'HTTP Webhook', method: 'post' }
      }
      if (path.endsWith('/paths/pet/get')) {
        return { label: '/pet', title: 'HTTP Endpoint', method: 'get' }
      }
      return { label: path.split('/').pop(), title: 'Page' }
    },
  }),
}))

const petstore = '/dashboard/http/services/Swagger%20Petstore'
const webhook = `${petstore}/webhooks/newPet/post`
const operation = `${petstore}/paths/pet/get`
const logs = '/dashboard/kafka/service/Kafka%20World/topics/gone'

const existingService = { name: 'Swagger Petstore', type: 'http', items: [{ name: '/pet', method: 'get' }], webhooks: [{ name: 'newPet', method: 'post' }] } as unknown as Service
const emptyService = { name: 'Swagger Petstore', type: 'http', items: [], webhooks: [] } as unknown as Service

let wrapper: VueWrapper

async function mountPinnedList(paths: string[], services: Service[]) {
  localStorage.setItem('dashboard-pinned', JSON.stringify(paths))
  const { default: PinnedList } = await import('./PinnedList.vue')
  wrapper = mount(PinnedList, {
    props: { services, servicesLoaded: true },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  })
  return wrapper
}

describe('PinnedList', () => {
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
  })

  afterEach(() => wrapper.unmount())

  it('shows the method badge of an available pin in its link', async () => {
    await mountPinnedList([webhook], [existingService])

    const badge = wrapper.get('a .badge.operation.post')
    expect(badge.text()).toBe('POST')
    expect(wrapper.find('.sidebar-entry-missing').exists()).toBe(false)
  })

  it('shows the method badge of a missing path pin before its name', async () => {
    await mountPinnedList([operation], [emptyService])

    const missing = wrapper.get('.sidebar-entry-missing')
    expect(missing.get('.badge.operation.get').text()).toBe('GET')
    expect(missing.text()).toMatch(/^GET\s*\/pet$/)
    expect(missing.get('button').attributes('aria-label')).toBe('Remove GET /pet from Pinned')
  })

  it('shows the method badge of a missing webhook pin before its name', async () => {
    await mountPinnedList([webhook], [emptyService])

    const missing = wrapper.get('.sidebar-entry-missing')
    expect(missing.get('.badge.operation.post').text()).toBe('POST')
    expect(missing.text()).toMatch(/^POST\s*newPet$/)
    expect(missing.get('button').attributes('aria-label')).toBe('Remove POST newPet from Pinned')
  })

  it('shows no badge for a missing pin without a method', async () => {
    await mountPinnedList([logs], [emptyService, { name: 'Kafka World', type: 'kafka', items: [] } as unknown as Service])

    const missing = wrapper.get('.sidebar-entry-missing')
    expect(missing.find('.badge').exists()).toBe(false)
    expect(missing.get('button').attributes('aria-label')).toBe('Remove gone from Pinned')
  })

  it('removes a missing pin with its button', async () => {
    await mountPinnedList([webhook], [emptyService])

    await wrapper.get('.sidebar-entry-missing button').trigger('click')

    expect(wrapper.find('.sidebar-entry-missing').exists()).toBe(false)
    expect(JSON.parse(localStorage.getItem('dashboard-pinned')!)).toEqual([])
  })
})
