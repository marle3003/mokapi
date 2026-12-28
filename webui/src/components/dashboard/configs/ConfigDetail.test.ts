import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answerBefore, refreshAll } from '@/test-support/dashboard-api'
import { loadConfigDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, fact, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// ace needs a layout: the stub shows the text and keeps what the view asks for
const goToErrorLine = vi.fn()
vi.mock('@/components/dashboard/SourceView.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: ['source', 'filename', 'url', 'errorLine', 'maxHeight'],
      setup(props, { expose }) {
        expose({ goToErrorLine })
        return () => h('pre', { 'data-content-type': props.source!.preview!.contentType, 'data-error-line': props.errorLine, 'data-filename': props.filename, 'data-url': props.url, 'data-max-height': props.maxHeight }, props.source!.preview!.content)
      },
    }),
  }
})

let api: typeof import('@/test-support/config-dashboard-api')
let ConfigDetail: typeof import('./ConfigDetail.vue').default
let entries: import('@/composables/config-provider').ConfigEntry[]

const fileOf = (path: string) => api.configFiles.find(f => f.url.includes(path))!
const mounted: VueWrapper[] = []

async function mountDetail(path: string, hash = '') {
  const id = path === 'gone' ? 'gone' : fileOf(path).id
  const { wrapper, router } = await api.mountAt(ConfigDetail, { id, entries }, `/config/${id}${hash}`)
  mounted.push(wrapper)
  await flushPromises()
  const tab = (name: string) => [...wrapper.element.querySelectorAll('[role="tab"]')].find(t => text(t)?.startsWith(name))!
  const openTab = async (name: string) => {
    await click(tab(name))
    await flushPromises()
  }
  return { wrapper, router, tab, openTab, element: wrapper.element as HTMLElement }
}

describe('ConfigDetail', () => {
  beforeEach(async () => {
    goToErrorLine.mockClear()
    api = await loadConfigDashboard()
    ConfigDetail = (await import('./ConfigDetail.vue')).default
    const { configSources } = await import('@/composables/config-provider')
    const { configEntries } = await import('@/composables/config-tree')
    entries = configEntries(configSources(api.configFiles))
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    delete (navigator as { clipboard?: unknown }).clipboard
    resetDashboard()
  })

  it('shows name, URL, error, facts and tabs in this order', async () => {
    const { element } = await mountDetail('orders/asyncapi.yaml')

    const order = ['h2', '.config-url', '[role="alert"]', 'dl', '[role="tablist"]']
      .map(selector => element.querySelector(selector)!)
    order.reduce((before, after) => {
      expect(before.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      return after
    })
    expect(text(element.querySelector('h2'))).toBe('asyncapi.yaml')
    expect(text(element.querySelector('.config-url span'))).toBe(fileOf('orders/asyncapi.yaml').url)
  })

  it('shows provider and last update, of a Git file also the branch', async () => {
    const git = await mountDetail('sensors/mqtt.yaml')

    expect(text(fact(git.element, 'Provider'))).toBe('Git')
    expect(git.element.querySelector('a[href$="/docs/configuration/dynamic/git"]')).not.toBeNull()
    expect(text(fact(git.element, 'Branch'))).toBe('main')
    expect(text(fact(git.element, 'Last update'))).toMatch(/\d\d:\d\d:\d\d .*ago/)

    const local = await mountDetail('mocks/petstore.yaml')
    expect(fact(local.element, 'Branch')).toBeUndefined()
  })

  it.each([['playground:///', 'Playground'], ['cli://', 'CLI']])('names the provider of %s, which has no documentation page', async (url, name) => {
    const { element } = await mountDetail(url)

    expect(text(fact(element, 'Provider'))).toBe(name)
    expect(fact(element, 'Provider')!.querySelector('a')).toBeNull()
  })

  it('copies the URL and says so', async () => {
    const writeText = vi.fn()
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const { element } = await mountDetail('playground:///')

    const button = element.querySelector('button[aria-label="Copy URL"]')!
    await click(button)
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('playground:/sensors.js')
    expect(button.querySelector('.bi-check-lg')).not.toBeNull()
    expect(text(element.querySelector('[role="status"]'))).toBe('URL copied')
  })

  it('shows the error with what Mokapi does now and marks the line in the source', async () => {
    const { element } = await mountDetail('orders/asyncapi.yaml')

    const alert = element.querySelector('[role="alert"]')!
    expect(text(alert)).toContain('Last change not applied')
    expect(text(alert)).toContain("Line 17: could not find expected ':'")
    expect(text(alert)).toContain('Mokapi still uses the version of')
    expect(element.querySelector('pre')!.getAttribute('data-error-line')).toBe('17')
  })

  it('goes to the line of the error with the button, each time', async () => {
    const { element } = await mountDetail('orders/asyncapi.yaml')

    const button = [...element.querySelectorAll('button')].find(b => text(b) === 'Go to line 17')!
    await click(button)
    await click(button)

    expect(goToErrorLine).toHaveBeenCalledTimes(2)
  })

  it('shows the whole message of an error without a line, without a button or a mark', async () => {
    const { element } = await mountDetail('inventory/openapi.yaml')

    expect(text(element.querySelector('.config-reason'))).toBe('info.title is required info.version is required')
    expect(text(element.querySelector('[role="alert"]'))).toContain('Not loaded')
    expect(element.textContent).not.toContain('Go to line')
    expect(element.querySelector('pre')!.getAttribute('data-error-line')).toBeNull()
  })

  it('has no Go to line on another tab than the source', async () => {
    const { element, openTab } = await mountDetail('orders/asyncapi.yaml')

    await openTab('Uses')

    expect(element.textContent).not.toContain('Go to line')
  })

  it('shows the content as it is, a broken file too, typed by its name', async () => {
    const { element } = await mountDetail('data/broken.json')

    const source = element.querySelector('pre')!
    expect(source.textContent).toBe(fileOf('data/broken.json').data)
    expect(source.getAttribute('data-content-type')).toBe('application/json')
    expect(source.getAttribute('data-filename')).toBe('broken.json')
    expect(source.getAttribute('data-url')).toBe(`/api/configs/${fileOf('data/broken.json').id}/data`)
  })

  // the editor draws every line of its height, a long file would block the page
  it.each([[2000, null], [2001, '700']])('shows a source with %i lines with a maximum height of %s', async (lines, height) => {
    answerBefore(url => url.pathname.endsWith('/data') ? new Response('a\n'.repeat(lines - 1) + 'a') : undefined)

    const { element } = await mountDetail('mocks/petstore.yaml')

    expect(element.querySelector('pre')!.getAttribute('data-max-height')).toBe(height)
  })

  it('says that the content could not be loaded and tries again', async () => {
    let failing = true
    answerBefore(url => failing && url.pathname.endsWith('/data') ? new Response('boom', { status: 500 }) : undefined)
    const { element } = await mountDetail('mocks/petstore.yaml')
    expect(text(element.querySelector('[role="alert"]'))).toContain('Source could not be loaded')

    failing = false
    await click([...element.querySelectorAll('button')].find(b => text(b) === 'Try again')!)
    await flushPromises()

    expect(element.querySelector('pre')!.textContent).toContain('Swagger Petstore')
  })

  it('counts what the file uses and what uses it', async () => {
    const { tab } = await mountDetail('schemas/common/error.yaml')

    expect(text(tab('Uses'))).toBe('Uses 0')
    expect(text(tab('Used by'))).toBe('Used by 2')
  })

  it('lists the used files with path, reason and age, and links them in the dashboard tab', async () => {
    const { element, openTab, router } = await mountDetail('orders/asyncapi.yaml')

    await openTab('Uses')
    const row = region(element, 'Config Data').querySelector('tbody tr')!

    expect(text(row.querySelector('a'))).toBe('orders/schemas/order.yaml')
    expect(text(row.querySelector('td:last-child'))).toContain('ago')
    await click(row.querySelector('a')!)
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe(`/config/${fileOf('orders/schemas/order.yaml').id}`)
  })

  it('shows the reason of a failed file in the list, and opens it with a click anywhere in the row', async () => {
    const { element, openTab, router } = await mountDetail('mocks/scripts/lib/pets.js')
    await openTab('Used by')

    const row = element.querySelector('tbody tr')!
    await click(row.querySelector('td:last-child')!)
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe(`/config/${fileOf('mocks/scripts/pets.js').id}`)
  })

  it.each([
    ['Uses', 'schemas/common/money.yaml', 'Uses no other file', 'It has no $ref, import or open() to another file.'],
    ['Used by', 'mocks/petstore.yaml', 'Not used by another file', 'Mokapi loaded it directly from /Users/anna/projects/shop/mocks.'],
    ['Used by', 'playground:///sensors.js', 'Not used by another file', 'Mokapi loaded it directly from the playground.'],
    ['Used by', 'cli://configs/0.json', 'Not used by another file', 'Mokapi loaded it directly from the CLI.'],
  ])('says why %s is empty', async (name, path, title, explanation) => {
    const { element, openTab } = await mountDetail(path)

    await openTab(name)

    expect(element.textContent).toContain(title)
    expect(element.textContent).toContain(explanation)
  })

  it('says that a file that Mokapi does not have (anymore) is not found, with a way back', async () => {
    const { element, router } = await mountDetail('gone')

    expect(element.textContent).toContain('Config not found')
    await click([...element.querySelectorAll('a')].find(a => text(a) === 'Show all configs')!)
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/configs')
  })

  it('takes over another error of a live update', async () => {
    const { wrapper, element } = await mountDetail('orders/asyncapi.yaml')

    await wrapper.setProps({ entries: entries.map(e => e.config.id === fileOf('orders/asyncapi.yaml').id ? { ...e, config: { ...e.config, error: undefined } } : e) })
    await refreshAll()

    expect(element.querySelector('[role="alert"]')).toBeNull()
    expect(element.querySelector('pre')!.getAttribute('data-error-line')).toBeNull()
  })
})
