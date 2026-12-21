import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

const recording = {
  'service_Petstore_webhook_newPet': [
    { method: 'post', operationId: 'newPetPost' },
    { method: 'put', operationId: 'newPetPut' },
  ],
}

describe('demo dashboard getHttpWebhooks', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(recording), { headers: { 'Content-Type': 'application/json' } })))
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  async function webhooks(name: string, method?: string) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    const result = useDemoDashboard().getHttpWebhooks('Petstore', name, method)
    await vi.waitFor(() => expect(result.isLoading.value).toBe(false))
    await nextTick()
    return result.operations.value
  }

  it('returns the recorded operations of the webhook', async () => {
    expect((await webhooks('newPet'))?.map(o => o.operationId)).toEqual(['newPetPost', 'newPetPut'])
  })

  it('filters by method, ignoring case', async () => {
    expect((await webhooks('newPet', 'PUT'))?.map(o => o.operationId)).toEqual(['newPetPut'])
  })

  it('is empty for a webhook that was not recorded', async () => {
    expect(await webhooks('unknown')).toEqual([])
  })
})

describe('demo dashboard getEvents', () => {
  // the recording stores the events newest first, like the dashboard API returns them
  const message = (index: number) => ({
    id: `m${index}`,
    traits: { namespace: 'http', type: 'stream-message', streamId: 's1' },
    time: '',
    data: { index },
  })
  const messages = [5, 4, 3, 2, 1].map(message)
  const stream = {
    events: messages.map(m => ({ id: m.id, traits: m.traits, time: m.time })),
    ...Object.fromEntries(messages.map(m => [`event_${m.id}`, m])),
  }

  beforeEach(() => {
    vi.resetModules()
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(stream), { headers: { 'Content-Type': 'application/json' } })))
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  async function listed(order: 'newest' | 'oldest' | undefined, page: number) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    const labels = [{ name: 'streamId', value: 's1' }]
    const result = useDemoDashboard().getEvents({ labels, page, size: 2, order })
    await vi.waitFor(() => expect(result.isLoading.value).toBe(false))
    await nextTick()
    return { ids: result.data.value.items.map(e => e.id), total: result.data.value.total }
  }

  it('lists the newest first by default', async () => {
    expect(await listed(undefined, 1)).toEqual({ ids: ['m5', 'm4'], total: 5 })
  })

  it('lists the oldest first and pages from the start with order oldest', async () => {
    expect(await listed('oldest', 1)).toEqual({ ids: ['m1', 'm2'], total: 5 })
    expect(await listed('oldest', 2)).toEqual({ ids: ['m3', 'm4'], total: 5 })
  })
})
