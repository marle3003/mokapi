import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answerBefore, json, refreshAll } from '@/test-support/dashboard-api'
import { loadConfigDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, text } from '@/test-support/dom-queries'
import { describeConfig } from '../../../../e2e/mocks/helpers'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/config-dashboard-api')
let ConfigsView: typeof import('./ConfigsView.vue').default

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200

const mounted: VueWrapper[] = []
const fileOf = (path: string) => api.configFiles.find(f => f.url.includes(path))!

async function mountView(path = '/configs') {
  const { wrapper, router } = await api.mountAt(ConfigsView, {}, path, true)
  mounted.push(wrapper)
  await flushPromises()
  const element = wrapper.element as HTMLElement
  const side = () => wrapper.find('.detail-side')
  const items = () => [...document.body.querySelectorAll<HTMLElement>('[role="treeitem"]')]
  const item = (name: string) => items().find(i => text(i.querySelector('.config-name')) === name)!
  const list = () => document.body.querySelector<HTMLElement>('.sides-left')
  const press = async (key: string, on: Element = document.body) => {
    on.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    await flushPromises()
  }
  return { wrapper, router, element, side, items, item, list, press }
}

// what the next load of the list answers
function answerList(files: ReturnType<typeof describeConfig>[] | Response) {
  answerBefore(url => url.pathname === '/api/configs' ? files instanceof Response ? files.clone() : new Response(JSON.stringify(files), { headers: { 'content-type': 'application/json' } }) : undefined)
}

describe('ConfigsView', () => {
  beforeEach(async () => {
    room = 1200
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
    api = await loadConfigDashboard()
    ConfigsView = (await import('./ConfigsView.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    vi.restoreAllMocks()
    resetDashboard()
  })

  it('shows the list and the start of the view without a selection', async () => {
    const { side, list } = await mountView()

    expect(list()!.getAttribute('aria-label')).toBe('Configs')
    expect(side().attributes('aria-label')).toBe('Overview')
    expect(side().text()).toContain('Changed last')
    expect(side().text()).toContain('Sources')
  })

  it('shows the file of the address on the right, with its folders open in the list', async () => {
    const { side, item } = await mountView(`/config/${fileOf('mocks/petstore.yaml').id}`)

    expect(side().attributes('aria-label')).toBe('Config')
    expect(side().get('h2').text()).toBe('petstore.yaml')
    expect(item('petstore.yaml').getAttribute('aria-selected')).toBe('true')
  })

  it('remembers the names of the files for the titles of their tabs', async () => {
    await mountView()

    const { configName } = await import('@/composables/config-names')
    expect(configName({ name: 'config', params: { id: fileOf('mocks/petstore.yaml').id } })).toBe('petstore.yaml')
  })

  it('opens and closes folders, and keeps them when the list changes', async () => {
    const { item } = await mountView()
    const folder = 'crm/customer-accounts/schemas'
    // 12 files and more: closed at first
    expect(item(folder).getAttribute('aria-expanded')).toBe('false')

    await click(item(folder))
    expect(item(folder).getAttribute('aria-expanded')).toBe('true')

    answerList(api.configFiles.filter(f => !f.url.includes('AccountV1Response')).map(describeConfig))
    await refreshAll()
    expect(item(folder).getAttribute('aria-expanded')).toBe('true')
    expect(item('CustomerRelationshipAccountV1Response.yaml')).toBeUndefined()
  })

  it('keeps filter, focus and scroll position through a live update', async () => {
    const { wrapper, item } = await mountView(`/config/${fileOf('mocks/petstore.yaml').id}`)
    await wrapper.get('input[type="search"]').setValue('yaml')
    const scroller = wrapper.get('.entry-scroll').element
    scroller.scrollTop = 40
    item('asyncapi.yaml').focus()

    answerList(api.configFiles.map(f => describeConfig({ ...f, error: undefined })))
    await refreshAll()

    expect(wrapper.get<HTMLInputElement>('input[type="search"]').element.value).toBe('yaml')
    expect(wrapper.get('.entry-scroll').element).toBe(scroller)
    expect(scroller.scrollTop).toBe(40)
    expect(document.activeElement).toBe(item('asyncapi.yaml'))
  })

  it('leads back to the start with Escape, but not out of the filter', async () => {
    const { wrapper, router, press } = await mountView(`/config/${fileOf('mocks/petstore.yaml').id}`)

    await press('Escape', wrapper.get('input[type="search"]').element)
    expect(router.currentRoute.value.name).toBe('config')

    await press('Escape')
    expect(router.currentRoute.value.name).toBe('configs')
  })

  describe('focus after Escape on the right side', () => {
    const petstore = () => `/config/${fileOf('mocks/petstore.yaml').id}`
    const nameOfFocused = () => text(document.activeElement!.querySelector('.config-name'))

    it('goes to the file in the tree', async () => {
      const { press } = await mountView(petstore())

      await press('Escape')

      expect(nameOfFocused()).toBe('petstore.yaml')
    })

    it('goes to the closed folder that has the file', async () => {
      const { side, items, press } = await mountView(petstore())
      // the root of the file provider
      const root = items().filter(i => i.getAttribute('aria-level') === '1')
        .find(i => i.querySelector('.bi-folder2'))!
      await click(root)

      await press('Escape', side().get('h2').element)

      expect(document.activeElement).toBe(root)
    })

    it('stays where it is in the list', async () => {
      const { item, press } = await mountView(petstore())
      item('asyncapi.yaml').focus()

      await press('Escape', item('asyncapi.yaml'))

      expect(document.activeElement).toBe(item('asyncapi.yaml'))
    })

    it('goes to the file when the list comes back in little room', async () => {
      room = 600
      const { press } = await mountView(petstore())

      await press('Escape')

      expect(nameOfFocused()).toBe('petstore.yaml')
    })
  })

  it('shows either the list or the file in little room, with a button back', async () => {
    room = 600
    const { router, side, list } = await mountView()
    expect(side().exists()).toBe(false)
    expect(list()).not.toBeNull()

    await router.push(`/config/${fileOf('mocks/petstore.yaml').id}`)
    await flushPromises()
    expect(list()).toBeNull()

    await click(side().get('.detail-back').element)
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('configs')
    expect(list()).not.toBeNull()
  })

  describe('states', () => {
    it('says that it loads', async () => {
      vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
      const { element } = await mountView()

      expect(element.textContent).toContain('Loading configs...')
    })

    it('says that the list could not be loaded and tries again', async () => {
      const stubbed = globalThis.fetch
      answerList(new Response('boom', { status: 500 }))
      const { element } = await mountView()
      expect(element.textContent).toContain('Configs could not be loaded')

      vi.stubGlobal('fetch', stubbed)
      await click([...element.querySelectorAll('button')].find(b => text(b) === 'Try again')!)
      await flushPromises()

      expect(element.textContent).toContain('Changed last')
    })

    it('keeps the list after a failed reload', async () => {
      const { element, item } = await mountView()

      answerList(new Response('boom', { status: 500 }))
      await refreshAll()

      expect(element.textContent).toContain('Configs could not be loaded')
      expect(item('github.com/acme/api-specs')).toBeDefined()
    })

    it('says why there are no configs and how to get some', async () => {
      vi.stubGlobal('fetch', vi.fn(() => json(null)))
      const { element } = await mountView()

      expect(element.textContent).toContain('No configs yet')
      expect(element.textContent).toContain('Mokapi has not loaded a specification or script. Start it with a folder or a file, for example')
      expect(element.querySelector('pre')!.textContent).toBe('mokapi ./mocks')
      expect(element.querySelector('a[href$="/docs/configuration/dynamic/overview"]')!.textContent).toBe('Configure providers')
      expect(element.querySelector('.sides-left')).toBeNull()
    })

    it('says that an unknown file is not found, the list still works', async () => {
      const { element, item } = await mountView('/config/gone')

      expect(element.textContent).toContain('Config not found')
      expect(item('github.com/acme/api-specs')).toBeDefined()
    })

    it('shows an error that appears with a live update', async () => {
      const petstore = fileOf('mocks/petstore.yaml')
      const { element, side } = await mountView(`/config/${petstore.id}`)
      expect(side().find('[role="alert"]').exists()).toBe(false)

      answerList(api.configFiles.map(f => describeConfig(f === petstore ? { ...f, error: { message: 'boom', line: 2 } } : f)))
      await refreshAll()

      expect(text(side().get('[role="alert"]').element)).toContain('Line 2: boom')
      expect(element.querySelector('[aria-label="Failed"]')!.textContent).toContain('petstore.yaml')
    })
  })
})
