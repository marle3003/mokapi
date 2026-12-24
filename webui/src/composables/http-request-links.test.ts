import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useHttpRequestLinks } from './http-request-links'

const config = ref<{ url: string } | null>(null)
const close = vi.fn()

vi.mock('vue-router', () => ({ useRoute: () => ({ query: { refresh: '5' } }) }))
vi.mock('@/composables/dashboard', () => ({
  getRouteName: (name: string) => ({ value: name }),
  useDashboard: () => ({ dashboard: { value: { getConfig: () => ({ config, close }) } } }),
}))

function links(traits: Record<string, string>, data: Partial<HttpEventData> = {}) {
  const event = ref({ traits: { namespace: 'http', ...traits }, data } as unknown as ServiceEvent)
  const scope = effectScope()
  const result = scope.run(() => useHttpRequestLinks(() => event.value))!
  return { ...result, event, scope }
}

describe('useHttpRequestLinks', () => {
  beforeEach(() => {
    config.value = null
    close.mockClear()
  })

  it('links the operation and the API of a request', () => {
    const { operationRoute, apiRoute, webhookRoute, scriptLink } = links({ name: 'Petstore', path: '/pet', method: 'POST' })

    expect(operationRoute.value).toBeDefined()
    expect(apiRoute.value).toMatchObject({ query: { refresh: '5' } })
    expect(webhookRoute.value).toBeUndefined()
    expect(scriptLink.value).toBeUndefined()
  })

  it('has only the API link for a request without an operation', () => {
    const { operationRoute, apiRoute } = links({ name: 'Petstore' })

    expect(operationRoute.value).toBeUndefined()
    expect(apiRoute.value).toBeDefined()
  })

  it('has no API link for a request of an unknown host', () => {
    expect(links({}).apiRoute.value).toBeUndefined()
  })

  it('links the webhook of a webhook call instead of the API', () => {
    const { webhookRoute, apiRoute } = links({ name: 'Petstore', webhook: 'newPet', method: 'POST' })

    expect(webhookRoute.value).toBeDefined()
    expect(apiRoute.value).toBeUndefined()
  })

  it('names the script by its id until its config is loaded, then by its file', async () => {
    const { scriptLink, scope } = links({ name: 'Petstore' }, { script: 'abc' })

    expect(scriptLink.value).toEqual({ to: { name: 'config', params: { id: 'abc' } }, name: 'abc' })

    config.value = { url: 'file:///scripts/webhook.ts' }
    await nextTick()
    expect(scriptLink.value?.name).toBe('webhook.ts')

    scope.stop()
    expect(close).toHaveBeenCalled()
  })
})
