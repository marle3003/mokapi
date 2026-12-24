import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref, type Ref } from 'vue'
import { useExampleRequest } from './use-example-request'
import type { HttpRequestLogProps } from './use-http-request-log'

interface Api { servers?: string[], operations?: Partial<HttpOperation>[] }

let apis: Record<string, Api>
let mode: 'live' | 'demo'
const loaded = ref(true)
const close = vi.fn()
const getService = vi.fn((name: string) => ({
  service: ref({ name, servers: apis[name]?.servers?.map(url => ({ url })) }),
  isLoading: ref(false),
  close,
}))
const getHttpOperations = vi.fn((name: string) => ({
  operations: ref(apis[name]?.operations ?? null),
  isLoading: { get value() { return !loaded.value } } as Ref<boolean>,
  close,
}))

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: { value: { getService, getHttpOperations } }, getMode: () => mode }),
}))

const get = (path: string, parameters?: Partial<HttpParameter>[]): Partial<HttpOperation> =>
  ({ method: 'get', path, parameters: parameters as HttpParameter[] })

async function command(props: HttpRequestLogProps, names: string[] = [], needed = () => true) {
  const scope = effectScope()
  const result = scope.run(() => useExampleRequest(props, () => names, needed))!
  for (let i = 0; i < 10; i++) {
    await nextTick()
  }
  return { result, scope }
}

const commandFor = async (props: HttpRequestLogProps, names: string[] = []) => (await command(props, names)).result.value

describe('useExampleRequest', () => {
  beforeEach(() => {
    mode = 'live'
    loaded.value = true
    vi.clearAllMocks()
    apis = {
      Petstore: {
        servers: ['http://localhost/v2/'],
        operations: [
          { method: 'post', path: '/pet' },
          get('/pet/{petId}', [{ name: 'petId', required: true }]),
          get('/pet/findByStatus', [{ name: 'status', required: true }]),
          get('/store/inventory', [{ name: 'limit', required: false }]),
          get('/user/logout'),
        ],
      },
    }
  })

  it('asks for the first GET without required parameters on the server of the API', async () => {
    expect(await commandFor({ serviceName: 'Petstore' })).toBe('curl http://localhost/v2/store/inventory')
  })

  it('skips a path with a variable, even without a declared parameter', async () => {
    apis.Petstore.operations = [get('/pet/{petId}'), get('/pets')]

    expect(await commandFor({ serviceName: 'Petstore' })).toBe('curl http://localhost/v2/pets')
  })

  it('uses only the path and method of an embedded log', async () => {
    expect(await commandFor({ serviceName: 'Petstore', path: '/user/logout' })).toBe('curl http://localhost/v2/user/logout')
    expect(await commandFor({ serviceName: 'Petstore', path: '/user/logout', method: 'GET' })).toBe('curl http://localhost/v2/user/logout')
    expect(await commandFor({ serviceName: 'Petstore', path: '/pet', method: 'POST' })).toBeUndefined()
    expect(await commandFor({ serviceName: 'Petstore', path: '/pet' })).toBeUndefined()
  })

  it.each([
    ['a relative server URL', ['/api/v3']],
    ['a server URL with variables', ['http://{host}/v2']],
    ['a server URL without host', ['http://:8080']],
    ['no server', []],
  ])('has no command with %s', async (_, servers) => {
    apis.Petstore.servers = servers

    expect(await commandFor({ serviceName: 'Petstore' })).toBeUndefined()
  })

  it('takes the first usable server', async () => {
    apis.Petstore.servers = ['/api', 'https://example.org']

    expect(await commandFor({ serviceName: 'Petstore' })).toBe('curl https://example.org/store/inventory')
  })

  it('quotes a URL that a shell would read differently', async () => {
    apis.Petstore.servers = ["http://localhost/a;b'c"]

    expect(await commandFor({ serviceName: 'Petstore' })).toBe(`curl 'http://localhost/a;b'\\''c/store/inventory'`)
  })

  it('takes the APIs in the order of the list and stops at the first match', async () => {
    apis = {
      A: { servers: ['/relative'], operations: [get('/a')] },
      B: { servers: ['http://b'] },
      C: { servers: ['http://c'], operations: [get('/c')] },
      D: { servers: ['http://d'], operations: [get('/d')] },
    }

    expect(await commandFor({}, ['A', 'B', 'C', 'D'])).toBe('curl http://c/c')
    expect(getService).not.toHaveBeenCalledWith('D', 'http')
  })

  it('waits for the operations before it goes to the next API', async () => {
    loaded.value = false
    const { result } = await command({ serviceName: 'Petstore' })

    expect(result.value).toBeUndefined()
    loaded.value = true
    await nextTick()

    expect(result.value).toBe('curl http://localhost/v2/store/inventory')
  })

  it('loads nothing while the command is not needed, and closes what it loaded', async () => {
    const needed = ref(false)
    const { result, scope } = await command({ serviceName: 'Petstore' }, [], () => needed.value)

    expect(getService).not.toHaveBeenCalled()
    expect(result.value).toBeUndefined()

    needed.value = true
    await nextTick()
    await nextTick()
    expect(result.value).toBe('curl http://localhost/v2/store/inventory')

    needed.value = false
    await nextTick()
    await nextTick()
    expect(result.value).toBeUndefined()
    expect(close).toHaveBeenCalledTimes(2)
    scope.stop()
  })

  it('has no command in the demo, which answers no request', async () => {
    mode = 'demo'

    expect(await commandFor({ serviceName: 'Petstore' })).toBeUndefined()
    expect(getService).not.toHaveBeenCalled()
  })
})
