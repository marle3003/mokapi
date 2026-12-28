import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ref } from 'vue'
import { configFiles } from '@/test-support/config-dashboard-api'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { configSources } from '@/composables/config-provider'
import { configTree, openFolders } from '@/composables/config-tree'
import { click, text } from '@/test-support/dom-queries'
import ConfigTree from './ConfigTree.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

const sources = configSources(configFiles)
const orders = configFiles.find(f => f.url.endsWith('orders/asyncapi.yaml'))!
const petstore = configFiles.find(f => f.url.endsWith('mocks/petstore.yaml'))!

const mounted: { unmount: () => void }[] = []

// every folder of the mock data is open unless `closed` says otherwise
async function mountTree(props: { current?: string, text?: string, closed?: string[] } = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes: viewlessRoutes([{ path: '/configs', name: 'configs' }, { path: '/config/:id', name: 'config' }]) })
  await router.push('/configs')
  const open = new Map([...openFolders(new Map(), configTree(sources)).keys()].map(path => [path, !props.closed?.some(c => path.endsWith(c))]))
  const wrapper: VueWrapper = mount(ConfigTree, {
    props: { sources, open, current: props.current, text: props.text ?? '', 'onUpdate:text': (value: string) => wrapper.setProps({ text: value }) },
    global: { plugins: [router] },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  await flushPromises()
  const element = wrapper.element as HTMLElement
  const items = () => [...element.querySelectorAll<HTMLElement>('[role="treeitem"]')]
  const item = (name: string) => items().find(i => text(i.querySelector('.config-name')) === name)!
  const failed = () => element.querySelector<HTMLElement>('[aria-label="Failed"]')
  const press = async (key: string, on = document.activeElement as HTMLElement) => {
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
    on.dispatchEvent(event)
    await flushPromises()
    return event
  }
  const focusedName = () => text(document.activeElement!.querySelector('.config-name'))
  return { wrapper, router, items, item, failed, press, focusedName }
}

describe('ConfigTree', () => {
  afterEach(() => mounted.splice(0).forEach(w => w.unmount()))

  it('shows Configs with the number of files and, in the error color, of failed ones', async () => {
    const { wrapper } = await mountTree()

    expect(text(wrapper.get('h2').element)).toBe('Configs')
    expect(text(wrapper.get('.config-count').element)).toBe(`${configFiles.length} files, 4 failed`)
    expect(wrapper.get('h2 a').attributes('href')).toBe('/configs')
  })

  it('shows no group and no number of failed files if nothing failed', async () => {
    const { wrapper } = await mountTree()

    await wrapper.setProps({ sources: configSources(configFiles.map(f => ({ ...f, error: undefined }))) })

    expect(wrapper.find('[aria-label="Failed"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('failed')
  })

  it('lists the failed files with path, age and reason above the tree', async () => {
    const { failed } = await mountTree()

    const entry = failed()!.querySelector('a[href="/config/' + orders.id + '"]')!
    expect(text(entry.querySelector('.config-name'))).toBe('orders/asyncapi.yaml')
    expect(text(entry.querySelector('.config-reason'))).toBe("Line 17: could not find expected ':'")
    expect(text(entry.querySelector('.config-age'))).not.toBe('')
  })

  it('has a tree with one root per source and one row per folder and file', async () => {
    const { wrapper, item } = await mountTree()

    expect(wrapper.get('[role="tree"]').attributes('aria-label')).toBe('Configs')
    const git = item('github.com/acme/api-specs')
    expect(git.getAttribute('aria-level')).toBe('1')
    expect(git.getAttribute('aria-expanded')).toBe('true')
    expect(text(git.querySelector('.config-meta'))).toBe('main · 17 files')
    expect(git.querySelector('.bi-git')).not.toBeNull()
    const file = item('petstore.yaml')
    expect(file.hasAttribute('aria-expanded')).toBe(false)
    expect(file.getAttribute('aria-selected')).toBe('false')
  })

  it('marks a failed file and, in a closed folder, counts its files and errors', async () => {
    const { item } = await mountTree({ closed: ['/orders'] })

    expect(text(item('orders').querySelector('.config-failed'))).toBe('1 failed')
    expect(text(item('orders').querySelector('.config-meta'))).toBe('2 files')
    expect(item('orders').getAttribute('aria-expanded')).toBe('false')
    expect(text(item('broken.json').querySelector('.config-failed'))).toBe('failed')
  })

  it('marks the current file', async () => {
    const { item } = await mountTree({ current: petstore.id })

    expect(item('petstore.yaml').getAttribute('aria-selected')).toBe('true')
    expect(item('petstore.yaml').getAttribute('aria-current')).toBe('page')
    expect(item('petstore.yaml').tabIndex).toBe(0)
    expect(item('broken.json').tabIndex).toBe(-1)
  })

  it('links a file to its view, staying in the dashboard tab', async () => {
    const { item, router } = await mountTree()

    await click(item('petstore.yaml'))
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe(`/config/${petstore.id}`)
    expect(window.history.state).toBeDefined()
  })

  it('keeps the refresh interval of the page in its links', async () => {
    const { item, router, wrapper } = await mountTree()

    await router.push('/configs?refresh=5')
    await flushPromises()

    expect(item('petstore.yaml').getAttribute('href')).toBe(`/config/${petstore.id}?refresh=5`)
    expect(wrapper.get('h2 a').attributes('href')).toBe('/configs?refresh=5')
  })

  it('moves the focus with the arrow keys and goes from a file to its folder with Left', async () => {
    const { item, press, focusedName } = await mountTree()
    item('petstore.yaml').focus()

    await press('ArrowUp')
    const above = focusedName()
    await press('ArrowDown')
    expect(focusedName()).toBe('petstore.yaml')
    expect(above).not.toBe('petstore.yaml')

    await press('ArrowLeft')
    expect(focusedName()).toBe('/Users/anna/projects/shop/mocks')
  })

  it('closes and opens a folder with Left and Right, Enter and a click', async () => {
    const { wrapper, item, press } = await mountTree()
    item('data').focus()

    await press('ArrowLeft')
    await press('Enter')
    await click(item('data'))

    const toggled = wrapper.emitted('toggle')!.map(e => (e[0] as string).split('/').pop())
    expect(toggled).toEqual(['data', 'data', 'data'])
  })

  it('leaves Enter on a file to the link, which selects it', async () => {
    const { item, press } = await mountTree()

    const event = await press('Enter', item('petstore.yaml'))

    expect(event.defaultPrevented).toBe(false)
  })

  it('leaves keys with a modifier to the browser', async () => {
    const { item } = await mountTree()
    item('petstore.yaml').focus()

    const event = new KeyboardEvent('keydown', { key: 'ArrowLeft', altKey: true, bubbles: true, cancelable: true })
    item('petstore.yaml').dispatchEvent(event)

    expect(event.defaultPrevented).toBe(false)
  })

  it('moves from the filter into the tree with Down', async () => {
    const { wrapper, press, focusedName } = await mountTree()
    const filter = wrapper.element.querySelector('input[type="search"]') as HTMLInputElement
    filter.focus()

    await press('ArrowDown', filter)

    expect(focusedName()).toBe('/Users/anna/projects/shop/mocks')
  })

  it('moves through the failed files with the arrow keys, with one Tab stop', async () => {
    const { failed, press } = await mountTree()
    const links = () => [...failed()!.querySelectorAll<HTMLElement>('a')]
    expect(links().map(l => l.tabIndex)).toEqual([0, -1, -1, -1])
    links()[0].focus()

    await press('ArrowDown')

    expect(document.activeElement).toBe(links()[1])
  })

  it('keeps one Tab stop in the failed files when the one that had it is fixed', async () => {
    const { wrapper, failed } = await mountTree()
    const links = () => [...failed()!.querySelectorAll<HTMLElement>('a')]
    links()[1].focus()
    await flushPromises()
    const fixed = links()[1].getAttribute('href')

    await wrapper.setProps({ sources: configSources(configFiles.map(f => fixed!.endsWith(f.id) ? { ...f, error: undefined } : f)) })

    expect(links().map(l => l.tabIndex)).toEqual([0, -1, -1])
  })

  it('shows all matches in open folders and hides the failed group while the filter has a text', async () => {
    const { failed, item } = await mountTree({ text: 'orders/asyncapi', closed: ['/orders', 'mocks'] })

    expect(failed()).toBeNull()
    expect(item('asyncapi.yaml')).toBeDefined()
    expect(item('petstore.yaml')).toBeUndefined()
  })

  it('shows the matches from the top when the filter changes', async () => {
    const { wrapper } = await mountTree()
    const scroller = wrapper.get('.entry-scroll').element
    scroller.scrollTop = 200

    await wrapper.setProps({ text: 'schemas' })

    expect(scroller.scrollTop).toBe(0)
  })

  it('finds a source by the name typed into the filter and brings all files back without it', async () => {
    const { wrapper, items, failed } = await mountTree()
    const files = () => items().filter(i => !i.hasAttribute('aria-expanded'))
    const all = files().length

    await wrapper.get('input[type="search"]').setValue('@acme/mail-mocks')

    expect(files()).toHaveLength(2)
    expect(failed()).toBeNull()

    await wrapper.get('input[type="search"]').setValue('')

    expect(files()).toHaveLength(all)
    expect(failed()).not.toBeNull()
  })

  it('goes with Down from the last failed file into the tree, and with Up back', async () => {
    const { failed, items, press } = await mountTree()
    const links = [...failed()!.querySelectorAll<HTMLElement>('a')]
    const last = links[links.length - 1]
    last.focus()

    await press('ArrowDown')

    expect(document.activeElement).toBe(items()[0])

    await press('ArrowUp')

    expect(document.activeElement).toBe(last)
  })

  it('says that nothing matches and clears the filter', async () => {
    const { wrapper, item } = await mountTree({ text: 'no such file' })
    expect(wrapper.text()).toContain('No match for "no such file"')

    await click(wrapper.get('.state-message button').element)
    await flushPromises()

    expect(item('petstore.yaml')).toBeDefined()
  })

  it('breaks a long name after separators and before capitals', async () => {
    const { item } = await mountTree()

    const name = item('CustomerRelationshipAccountV1Response.yaml').querySelector('.config-name')!
    expect(name.querySelectorAll('wbr').length).toBeGreaterThan(2)
  })

  it('shows the source of failed files that have the same path', async () => {
    const { wrapper, failed } = await mountTree()
    const sourceNames = () => [...failed()!.querySelectorAll('.config-source')].map(text)
    expect(sourceNames()).toEqual([])

    const twin = { ...orders, id: 'twin', url: 'https://specs.example.com/orders/asyncapi.yaml', provider: 'http' }
    await wrapper.setProps({ sources: configSources([...configFiles, twin]) })

    expect(sourceNames()).toHaveLength(2)
    expect(sourceNames()).toContain('specs.example.com')
  })
})
