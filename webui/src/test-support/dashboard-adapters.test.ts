import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, ref } from 'vue'
import FilterChipBar from '@/components/dashboard/log/FilterChipBar.vue'
import { loadJobDashboard, loadKafkaDashboard, loadPlaygroundDashboard, loadSystemDashboard, resetDashboard } from './dashboard-lifecycle'
import { addFilter, addFilterMenu } from './dom-queries'

// The answers that the adapters give for the endpoints that the log views of later tests ask for.

afterEach(resetDashboard)

const api = (path: string, init?: RequestInit) => fetch(path, init)

describe('job-dashboard-api', () => {
  it('lists the configs of the scripts that start the jobs', async () => {
    const adapter = await loadJobDashboard()

    const list = await (await api('/api/configs')).json()

    expect(list.map((c: { url: string }) => c.url)).toEqual(Object.values(adapter.configs).map(c => c.url))
  })

  it('answers a config and its source with the file name in the header', async () => {
    const adapter = await loadJobDashboard()
    const [id, config] = Object.entries(adapter.configs)[0]

    expect(await (await api(`/api/configs/${id}`)).json()).toEqual(config)
    const data = await api(`/api/configs/${id}/data`)
    expect(await data.text()).toBe(config.data)
    expect(data.headers.get('Content-Disposition')).toBe(`inline; filename="${config.filename}"`)
  })

  it('answers 404 for a config that does not exist', async () => {
    await loadJobDashboard()

    expect((await api('/api/configs/unknown')).status).toBe(404)
    expect((await api('/api/configs/unknown/data')).status).toBe(404)
  })
})

describe('kafka-dashboard-api', () => {
  it('lists the clusters for type=kafka only', async () => {
    const adapter = await loadKafkaDashboard()

    const list = await (await api('/api/services?type=kafka')).json()

    expect(list.map((s: { name: string, type: string }) => [s.name, s.type])).toEqual(adapter.clusters.map(c => [c.name, 'kafka']))
    expect((await api('/api/services?type=http')).status).toBe(404)
  })
})

describe('playground-dashboard-api', () => {
  it('lists the scripts and gives the output after `since`', async () => {
    const adapter = await loadPlaygroundDashboard()

    expect(await (await api('/api/playground/scripts')).json()).toEqual(adapter.scripts)
    const output = await (await api('/api/playground/scripts/orders.ts/output?since=1')).json()
    expect(output).toEqual({ lines: adapter.lines.slice(1), next: expect.any(Number) })
  })

  it('has every state of a script, sorted by name like the real list', async () => {
    const adapter = await loadPlaygroundDashboard()

    const names = adapter.scripts.map(s => s.name)
    expect(names).toEqual([...names].sort())
    expect(adapter.scripts.filter(s => s.status === 'error').map(s => s.error?.line)).toEqual([2, undefined])
    expect(adapter.scripts.find(s => !s.loaded)?.name).toBe('warmup.js')
    expect(Math.max(...names.map(n => n.length))).toBeGreaterThan(60)
    expect(adapter.scripts.length).toBeGreaterThan(20)
  })

  it('answers 404 for the output of a script that does not run', async () => {
    await loadPlaygroundDashboard()

    expect((await api('/api/playground/scripts/gone.ts/output')).status).toBe(404)
  })

  it('echoes the source of a PUT as a running script of the next run, answers a DELETE with 204 and records both', async () => {
    const adapter = await loadPlaygroundDashboard()

    const put = await api('/api/playground/scripts/orders.ts', { method: 'PUT', body: JSON.stringify({ source: 'x' }) })
    const del = await api('/api/playground/scripts/orders.ts', { method: 'DELETE' })

    expect(await put.json()).toEqual({ name: 'orders.ts', source: 'x', status: 'running', run: 2 })
    expect(del.status).toBe(204)
    expect(adapter.scriptRequests('PUT')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: '{"source":"x"}' }])
    expect(adapter.scriptRequests('DELETE')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: undefined }])
  })

  it('answers the event that the last line links to, and 404 for another', async () => {
    const adapter = await loadPlaygroundDashboard()

    expect((await api(`/api/events/${adapter.lines[2].eventId}`)).status).toBe(200)
    expect((await api('/api/events/unknown')).status).toBe(404)
  })

  describe('output of payments.ts', () => {
    const output = async () => (await (await api('/api/playground/scripts/payments.ts/output?since=0')).json()).lines as typeof import('../../e2e/mocks/playground').lines

    it('is written as Mokapi writes it: numbered across all scripts, a handled line without a message, loaded with the name', async () => {
      await loadPlaygroundDashboard()
      const lines = await output()

      const seqs = lines.map(l => l.seq)
      expect(seqs).toEqual([...seqs].sort((a, b) => a - b))
      expect(new Set(seqs).size).toBe(seqs.length)
      expect(lines.filter(l => l.kind === 'handled').map(l => [l.level, l.message])).toEqual([['log', ''], ['log', '']])
      expect(lines.filter(l => l.kind === 'loaded').map(l => [l.level, l.message])).toEqual([['log', 'payments.ts loaded'], ['log', 'payments.ts loaded']])
      expect(lines.filter(l => l.kind === 'failed').map(l => l.level)).toEqual(['error'])
      expect(new Set(lines.map(l => l.run)).size).toBe(3)
    })

    it('has a request of 28 lines with the error as the 20th', async () => {
      const adapter = await loadPlaygroundDashboard()

      const request = (await output()).filter(l => l.eventId === adapter.eventIds.requestPost)

      expect(request).toHaveLength(28)
      expect(request.map(l => l.level).indexOf('error')).toBe(19)
    })

    it('links events that exist, except the one that is gone and the one that appears later', async () => {
      const adapter = await loadPlaygroundDashboard()
      const { gone, later, ...others } = adapter.eventIds

      for (const id of Object.values(others)) {
        expect((await api(`/api/events/${id}`)).status, id).toBe(200)
      }
      expect((await api(`/api/events/${gone}`)).status).toBe(404)
      expect((await api(`/api/events/${later}`)).status).toBe(404)
      const lines = await output()
      const newest = lines[lines.length - 1]
      expect(newest.eventId).toBe(later)
      expect(Date.parse(newest.time) - Date.parse(lines.find(l => l.eventId === gone)!.time)).toBeGreaterThan(30_000)
    })
  })

  it('has a load with seven lines and six requests in ticker.js, then adds one request with each poll, from the seq it is asked for', async () => {
    await loadPlaygroundDashboard()

    const first = await (await api('/api/playground/scripts/ticker.js/output?since=0')).json()
    const second = await (await api(`/api/playground/scripts/ticker.js/output?since=${first.next}`)).json()
    const again = await (await api(`/api/playground/scripts/ticker.js/output?since=${first.next}`)).json()

    expect(first.lines.map((l: { kind?: string }) => l.kind)).toEqual(['loaded', ...Array(13).fill(undefined)])
    expect(first.lines.filter((l: { eventId?: string }) => !l.eventId)).toHaveLength(8)
    expect(second.lines).toHaveLength(1)
    expect(second.lines[0].eventId).toBeTruthy()
    expect(second.next).toBeGreaterThan(first.next)
    expect(again).toEqual(second)
    expect((await api(`/api/events/${second.lines[0].eventId}`)).status).toBe(200)
  })
})

describe('Add filter in dom-queries', () => {
  const Host = defineComponent({
    components: { FilterChipBar },
    setup: () => ({ editing: ref<string>(), addable: [{ field: 'name', label: 'Name' }, { field: 'client', label: 'Client' }] }),
    template: `<filter-chip-bar :chips="[]" :addable="addable" :field-label="f => f" v-model:editing="editing">
      <template #editor="{ field }"><input :aria-label="field"></template></filter-chip-bar>`,
  })

  it('names the fields of the menu', async () => {
    const view = mount(Host)

    expect(await addFilterMenu(view)).toEqual(['Name', 'Client'])
  })

  it('opens the popover of a field', async () => {
    const view = mount(Host)

    await addFilter(view, 'Client')

    expect(view.find('input[aria-label="client"]').exists()).toBe(true)
  })
})

describe('system-dashboard-api', () => {
  const memory = async (path = '/api/system/memory') => (await api(path)).json() as Promise<SystemMemory>

  it('answers the case `warning` of the memory and the startup values `values` unless a test says otherwise', async () => {
    const adapter = await loadSystemDashboard()

    expect(await memory()).toEqual(adapter.systemMemory('warning', 'ready'))
    expect(await (await api('/api/system/config')).json()).toEqual(adapter.systemConfig('values'))
  })

  it('answers the case that a test picks, by name or as an answer of its own', async () => {
    const adapter = await loadSystemDashboard()

    adapter.stubDashboardFetch({ memory: 'fits', index: 'building', startup: 'nothingSet' })
    expect(await memory()).toEqual(adapter.systemMemory('fits', 'building'))
    expect((await (await api('/api/system/config')).json()).configFile).toBeUndefined()

    const own = adapter.systemMemory('noApi')
    adapter.stubDashboardFetch({ memory: { ...own, go: { heap: 1, system: 2 } } })
    expect((await memory()).go).toEqual({ heap: 1, system: 2 })
  })

  it('answers 404 for another path of the API', async () => {
    await loadSystemDashboard()

    expect((await api('/api/system/events')).status).toBe(404)
  })

  it('mounts a view at an address of the System routes', async () => {
    const adapter = await loadSystemDashboard()
    const { defineComponent } = await import('vue')
    const { systemSidesOf } = await import('@/composables/system-sides')

    const { router } = await adapter.mountAt(defineComponent({ render: () => null }), {}, '/system/stores/kafka/Orders')

    expect(systemSidesOf(router.currentRoute.value)?.selection).toEqual({ kind: 'api', type: 'kafka', name: 'Orders' })
  })

  describe('the data has the shape of the real API', () => {
    const kinds = ['path', 'webhook', 'stream', 'topic', 'channel', 'job', 'none']
    const types = ['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail', 'job', 'log', 'httpClient', 'other']
    const protocols = types.slice(0, 6)
    const sources = ['cli', 'env', 'file', 'arg', 'default']

    // an optional field is missing, never null, and every other field has the type of runtime/runtime_memory.go
    function problemsOf(answer: SystemMemory): string[] {
      const problems: string[] = []
      const check = (ok: boolean, what: string) => { if (!ok) problems.push(what) }
      const count = (n: unknown) => typeof n === 'number' && Number.isInteger(n) && n >= 0
      check(JSON.stringify(answer).indexOf('null') < 0, 'has null')
      check(count(answer.go.heap) && count(answer.go.system), 'go')
      check(answer.go.memoryLimit === undefined || count(answer.go.memoryLimit), 'memoryLimit')
      check(!answer.container || (count(answer.container.usage) && (answer.container.limit === undefined || answer.container.limit > 0)), 'container')
      for (const size of [answer.eventStores.default, ...answer.eventStores.groups]) {
        const { entry, key, source, name } = size.sizeFrom
        check(count(size.size) && size.size > 0, `size of ${JSON.stringify(size)}`)
        check(['api', 'default', 'builtin'].includes(entry), `entry ${entry}`)
        check((key === undefined) === (entry === 'builtin'), `key of ${entry}`)
        check(source === undefined || sources.includes(source), `source ${source}`)
        check(name === undefined || ['cli', 'env'].includes(source ?? ''), `name of ${source}`)
      }
      check(answer.eventStores.default.streamSize !== undefined, 'streamSize of the default')
      for (const group of answer.eventStores.groups) {
        check(types.includes(group.type), `type ${group.type}`)
        check((group.streamSize !== undefined) === (group.type === 'http'), `streamSize of ${group.type}`)
        check(group.stores.length > 0, `stores of ${group.type}`)
        for (const store of group.stores) {
          check(kinds.includes(store.kind), `kind ${store.kind}`)
          check((store.name === undefined) === (store.kind === 'none' && protocols.concat('log', 'httpClient').includes(group.type)), `name of ${store.kind}`)
          check(count(store.events) && count(store.max) && count(store.bytes), `numbers of ${store.name}`)
          check(store.events <= store.max, `${store.name} has more events than its maximum`)
          check((store.events === 0) === (store.bytes === 0), `${store.name} has bytes without events or the other way round`)
          check(store.max === (store.kind === 'stream' ? group.streamSize : group.size), `maximum of ${store.name}`)
        }
      }
      const index = answer.searchIndex
      check(['off', 'building', 'ready', 'failed'].includes(index.state) && typeof index.inMemory === 'boolean', 'index')
      check((index.reason !== undefined) === (index.state === 'failed'), 'reason')
      check(index.documents === undefined || count(index.documents), 'documents')
      check((index.documents !== undefined) === (index.state === 'ready'), 'documents only of a ready index')
      check((index.bytes !== undefined) === (index.state === 'ready' && !index.inMemory), 'bytes only of an index on disk')
      check((index.location === undefined) === (index.inMemory || index.state === 'off'), 'location')
      return problems
    }

    it('is right for every case of the memory with every state of the index', async () => {
      const adapter = await loadSystemDashboard()
      const stateOf = { ready: 'ready', inMemory: 'ready', building: 'building', off: 'off', failed: 'failed' }

      for (const memoryCase of adapter.memoryCaseNames) {
        for (const indexCase of adapter.searchIndexCaseNames) {
          const answer = adapter.systemMemory(memoryCase, indexCase)
          expect(answer.searchIndex.state, indexCase).toBe(stateOf[indexCase])
          expect(problemsOf(answer), `${memoryCase} / ${indexCase}`).toEqual([])
        }
      }
    })

    it('is right for the startup values', async () => {
      const adapter = await loadSystemDashboard()

      for (const startupCase of adapter.startupCaseNames) {
        const report = adapter.systemConfig(startupCase)
        expect(JSON.stringify(report), startupCase).not.toContain('null')
        // the values by key, then the defaults by key
        const keys = (source: (s: string) => boolean) => report.values.filter(v => source(v.source)).map(v => v.key)
        const set = keys(s => s !== 'default')
        const defaults = keys(s => s === 'default')
        expect(set, startupCase).toEqual([...set].sort())
        expect(defaults, startupCase).toEqual([...defaults].sort())
        expect(report.values.map(v => v.source), startupCase).toEqual([...report.values.map(v => v.source)].sort((a, b) => Number(a === 'default') - Number(b === 'default')))
        // a key is listed once, under the winner
        expect(new Set(report.values.map(v => v.key)).size, startupCase).toBe(report.values.length)
        for (const value of report.values) {
          expect(sources, value.key).toContain(value.source)
          expect(value.name === undefined || ['cli', 'env'].includes(value.source), `name of ${value.key}`).toBe(true)
          expect(value.secret === undefined || value.secret === true, `secret of ${value.key}`).toBe(true)
        }
        // the config file and where Mokapi looked are never both there
        expect((report.configFile === undefined) === (report.searched !== undefined), startupCase).toBe(true)
        // an empty default is not listed
        expect(report.values.filter(v => v.source === 'default' && v.value === ''), startupCase).toEqual([])
      }
    })
  })

  describe('the cases the views need', () => {
    const KB = 1024
    const sum = (n: number[]) => n.reduce((a, b) => a + b, 0)
    const groupBytes = (g: SystemMemory['eventStores']['groups'][number]) => sum(g.stores.map(s => s.bytes))
    const total = (m: SystemMemory) => sum(m.eventStores.groups.map(groupBytes))
    // what the stores can still grow by: stores that have events, up to their maximum
    const growth = (m: SystemMemory) => sum(m.eventStores.groups.flatMap(g => g.stores.filter(s => s.events).map(s => s.bytes / s.events * s.max - s.bytes)))
    const warns = (m: SystemMemory) => m.container?.limit !== undefined && m.container.usage + growth(m) > m.container.limit
    const group = (m: SystemMemory, type: string, name?: string) => m.eventStores.groups.find(g => g.type === type && g.name === name)

    it('warns in `warning`, because the container usage plus the growth is above its limit of 512 MB, and not in `fits`', async () => {
      const adapter = await loadSystemDashboard()
      const warning = adapter.systemMemory('warning')
      const fits = adapter.systemMemory('fits')

      expect(warning.container?.limit).toBe(512 * KB * KB)
      expect(warns(warning)).toBe(true)
      // it fits now, only the growth of the stores is too much
      expect(warning.container!.usage).toBeLessThan(warning.container!.limit!)
      expect(warns(fits)).toBe(false)
      expect(warning.go.memoryLimit).toBeDefined()
    })

    it('has a container without a limit, no container, and no warning in either', async () => {
      const adapter = await loadSystemDashboard()
      const noLimit = adapter.systemMemory('noLimit')
      const noContainer = adapter.systemMemory('noContainer')

      expect(noLimit.container).toEqual({ usage: expect.any(Number) })
      expect(noContainer.container).toBeUndefined()
      expect(warns(noLimit) || warns(noContainer)).toBe(false)
    })

    it('has the Go heap above the estimate of the stores, so the rest is the difference', async () => {
      const adapter = await loadSystemDashboard()

      for (const name of adapter.memoryCaseNames) {
        const answer = adapter.systemMemory(name)
        expect(answer.go.heap, name).toBeGreaterThan(total(answer))
        expect(answer.go.system, name).toBeGreaterThan(answer.go.heap)
        expect(answer.container === undefined || answer.container.usage > answer.go.system, name).toBe(true)
      }
    })

    it('has two APIs with the same name in two protocols, listed in no order', async () => {
      const adapter = await loadSystemDashboard()
      const answer = adapter.systemMemory('warning')

      expect(group(answer, 'http', 'Orders')).toBeDefined()
      expect(group(answer, 'kafka', 'Orders')).toBeDefined()
      const sizes = answer.eventStores.groups.map(groupBytes)
      expect(sizes).not.toEqual([...sizes].sort((a, b) => b - a))
    })

    it('has an API with more than 20 paths with events, one with six paths without events, and a long name', async () => {
      const adapter = await loadSystemDashboard()
      const answer = adapter.systemMemory('warning')

      const withEvents = (g: SystemMemory['eventStores']['groups'][number]) => g.stores.filter(s => s.events > 0 && s.kind === 'path')
      expect(answer.eventStores.groups.some(g => withEvents(g).length > 20)).toBe(true)
      const petstore = group(answer, 'http', 'Swagger Petstore')!
      expect(petstore.stores.filter(s => s.events === 0 && s.kind === 'path')).toHaveLength(6)
      expect(petstore.stores.some(s => s.kind === 'webhook')).toBe(true)
      expect(petstore.stores.some(s => s.kind === 'none')).toBe(true)
      expect(Math.max(...answer.eventStores.groups.map(g => (g.name ?? '').length))).toBeGreaterThan(60)
      expect(Math.max(...answer.eventStores.groups.flatMap(g => g.stores.map(s => (s.name ?? '').length)))).toBeGreaterThan(60)
    })

    it('has a stream of an own entry, with the stream size as its maximum, and a path of the same name', async () => {
      const adapter = await loadSystemDashboard()
      const crm = group(adapter.systemMemory('warning'), 'http', 'CRM API')!

      expect(crm.sizeFrom).toEqual({ entry: 'api', key: 'event.store.CRM API.size', source: 'file' })
      expect(crm.size).toBe(200)
      expect(crm.streamSize).toBe(1000)
      const events = crm.stores.filter(s => s.name === '/events')
      expect(events.map(s => [s.kind, s.max])).toEqual([['path', 200], ['stream', 1000]])
    })

    it('has the default size from an environment variable, and the stores without an API', async () => {
      const adapter = await loadSystemDashboard()
      const answer = adapter.systemMemory('warning')

      expect(answer.eventStores.default).toEqual({
        size: 500, streamSize: 1000,
        sizeFrom: { entry: 'default', key: 'event.store.default.size', source: 'env', name: 'MOKAPI_EVENT_STORE_DEFAULT_SIZE' },
      })
      expect(answer.eventStores.groups.filter(g => g.name === undefined).map(g => g.type).sort()).toEqual(['httpClient', 'log', 'other'])
      expect(answer.eventStores.groups.filter(g => g.type === 'job').map(g => g.name)).toEqual(['stock sync', 'nightly report'])
      expect(group(answer, 'other')!.stores).toEqual([{ kind: 'none', name: 'http', events: 0, max: 500, bytes: 0 }])
    })

    it('has no event in `noEvents` except the log lines, and no API in `noApi`', async () => {
      const adapter = await loadSystemDashboard()
      const noEvents = adapter.systemMemory('noEvents')
      const noApi = adapter.systemMemory('noApi')

      const withEvents = (m: SystemMemory) => m.eventStores.groups.filter(g => groupBytes(g) > 0).map(g => g.type)
      expect(withEvents(noEvents)).toEqual(['log'])
      expect(noEvents.eventStores.groups.filter(g => protocols().includes(g.type))).not.toHaveLength(0)
      expect(noApi.eventStores.groups.filter(g => protocols().includes(g.type))).toEqual([])
      expect(withEvents(noApi)).toEqual(['log'])
    })

    it('has more than 40 more APIs in `manyApis`', async () => {
      const adapter = await loadSystemDashboard()

      const many = adapter.systemMemory('manyApis')
      const warning = adapter.systemMemory('warning')

      expect(many.eventStores.groups.length - warning.eventStores.groups.length).toBe(42)
      expect(new Set(many.eventStores.groups.map(g => `${g.type}/${g.name}`)).size).toBe(many.eventStores.groups.length)
    })

    function protocols() {
      return ['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail']
    }

    it('has every source, a value that replaces others, masked secrets, a visible path of a key, and a value set to nothing', async () => {
      const adapter = await loadSystemDashboard()
      const report = adapter.systemConfig('values')
      const byKey = (key: string) => report.values.find(v => v.key === key)!

      expect(new Set(report.values.map(v => v.source))).toEqual(new Set(['cli', 'arg', 'env', 'file', 'default']))
      expect(report.configFile).toBe('/etc/mokapi/mokapi.yaml')
      expect(byKey('log.level').replaces).toEqual([{ source: 'env', name: 'MOKAPI_LOG_LEVEL', value: 'warn' }, { source: 'file', value: 'info' }])
      expect(byKey('event.store.default.size')).toMatchObject({ source: 'env', name: 'MOKAPI_EVENT_STORE_DEFAULT_SIZE', replaces: [{ source: 'file', value: '100' }] })
      expect(byKey('rootCaKey')).toMatchObject({ value: '••••••', secret: true, replaces: [{ source: 'file', value: '••••••' }] })
      expect(byKey('providers.http.urls[0]')).toMatchObject({ source: 'arg', secret: true, value: expect.stringContaining('?token=••••••') })
      expect(byKey('providers.git.repositories[0].auth.github.privateKey')).toEqual(expect.objectContaining({ value: '/run/secrets/github-app.pem' }))
      expect(byKey('providers.git.repositories[0].auth.github.privateKey').secret).toBeUndefined()
      expect(byKey('api.search.indexPath')).toMatchObject({ value: '', source: 'env' })
      // a value that is masked says so
      expect(report.values.filter(v => v.value.includes('••••••')).every(v => v.secret)).toBe(true)
    })

    it('has Startup without a config file, with the places Mokapi looked, and with nothing set', async () => {
      const adapter = await loadSystemDashboard()
      const noFile = adapter.systemConfig('noConfigFile')
      const nothing = adapter.systemConfig('nothingSet')

      for (const report of [noFile, nothing]) {
        expect(report.configFile).toBeUndefined()
        expect(report.searched!.length).toBeGreaterThan(1)
        expect(report.searched!.every(path => path.startsWith('/'))).toBe(true)
      }
      expect(noFile.values.some(v => v.source === 'file')).toBe(false)
      expect(noFile.values.some(v => v.source === 'env')).toBe(true)
      expect(noFile.values.flatMap(v => v.replaces ?? []).some(r => r.source === 'file')).toBe(false)
      expect(nothing.values.every(v => v.source === 'default')).toBe(true)
    })
  })
})
