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
