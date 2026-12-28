import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, ref } from 'vue'
import FilterChipBar from '@/components/dashboard/log/FilterChipBar.vue'
import { loadJobDashboard, loadKafkaDashboard, loadPlaygroundDashboard, resetDashboard } from './dashboard-lifecycle'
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
