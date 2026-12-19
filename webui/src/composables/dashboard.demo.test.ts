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
