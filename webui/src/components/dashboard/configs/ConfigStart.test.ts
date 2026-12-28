import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadConfigDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/config-dashboard-api')
const mounted: VueWrapper[] = []

async function mountStart(files = api.configFiles) {
  const ConfigStart = (await import('./ConfigStart.vue')).default
  const { configSources } = await import('@/composables/config-provider')
  const { wrapper, router } = await api.mountAt(ConfigStart, { sources: configSources(files) })
  mounted.push(wrapper)
  const table = (name: string) => wrapper.element.querySelector(`table[aria-label="${name}"]`)!
  return { router, table }
}

describe('ConfigStart', () => {
  beforeEach(async () => {
    api = await loadConfigDashboard()
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  it('shows the five files that changed last, newest first', async () => {
    const { table } = await mountStart()

    const names = [...table('Changed last').querySelectorAll('tbody a')].map(a => text(a))
    expect(names).toEqual(['scripts/place-orders.ts', 'petstore.yaml', 'scripts/pets.js', 'orders/asyncapi.yaml', 'schemas/pet.yaml'])
    expect(text(table('Changed last').querySelector('.config-reason'))).toContain('Line 2: module ./lib/customers.js not found')
  })

  it('lists the sources with their location, branch and number of files', async () => {
    const { table } = await mountStart()

    const rows = tableRows(table('Sources'))
    expect(rows).toContainEqual(['Git', 'github.com/acme/api-specs branch main', '17'])
    expect(rows).toContainEqual(['NPM', '@acme/mail-mocks', '2'])
    expect(rows.map(r => r[0])).toEqual(['File', 'Git', 'HTTP', 'NPM', 'NPM', 'Playground', 'CLI'])
  })

  it('opens a file in the dashboard tab', async () => {
    const { table, router } = await mountStart()

    await click(table('Changed last').querySelector('tbody a')!)
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('config')
  })

  // Uses and Used by are the same table
  it('shows the source of files that have the same path', async () => {
    const petstore = api.configFiles.find(f => f.url.endsWith('mocks/petstore.yaml'))!
    const twin = { ...petstore, id: 'twin', url: 'https://specs.example.com/petstore.yaml', provider: 'http' }
    const { table } = await mountStart([...api.configFiles, twin])

    const sourceNames = [...table('Changed last').querySelectorAll('.config-source')].map(text)
    expect(sourceNames).toHaveLength(2)
    expect(sourceNames).toContain('specs.example.com')
  })
})
