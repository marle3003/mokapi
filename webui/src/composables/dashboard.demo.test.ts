import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

const recording = {
  'service_Petstore_operations': [
    { method: 'get', path: '/pet/{petId}', operationId: 'getPetById' },
    { method: 'post', path: '/pet/{petId}', operationId: 'updatePet' },
    { method: 'get', path: '/store', operationId: 'getStore' },
  ],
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

describe('demo dashboard getEvents without a recording', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('has the error of the recording and loads it again on refresh', async () => {
    let response = () => new Response('missing', { status: 404, statusText: 'Not Found' })
    vi.stubGlobal('fetch', vi.fn(async () => response()))
    const { useDemoDashboard } = await import('./dashboard.demo')
    const result = useDemoDashboard().getEvents({ labels: [], page: 1, size: 25 })
    await vi.waitFor(() => expect(result.error.value).toContain('Not Found'))
    expect(result.hasData.value).toBe(false)

    response = () => new Response(JSON.stringify({ events: [] }), { headers: { 'Content-Type': 'application/json' } })
    result.refresh()

    await vi.waitFor(() => expect(result.hasData.value).toBe(true))
    expect(result.error.value).toBeNull()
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

describe('demo dashboard getService', () => {
  const recordingWithPetstore = { 'service_Petstore': { name: 'Petstore', type: 'http' } }

  beforeEach(() => {
    vi.resetModules()
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const json = (body: object) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })

  async function getService(name: string) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    return useDemoDashboard().getService(name, 'http')
  }

  it('has the recorded service', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json(recordingWithPetstore)))

    const result = await getService('Petstore')

    await vi.waitFor(() => expect(result.service.value?.name).toBe('Petstore'))
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('has neither service nor failure while the recording loads', async () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})))

    const result = await getService('Petstore')

    expect(result.service.value).toBeNull()
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('is not found when the recording has no such service', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json(recordingWithPetstore)))

    const result = await getService('Unknown')

    await vi.waitFor(() => expect(result.notFound.value).toBe(true))
    expect(result.service.value).toBeNull()
    expect(result.error.value).toBeNull()
  })

  it('has the error of the recording and loads it again on refresh', async () => {
    let response = () => new Response('missing', { status: 404, statusText: 'Not Found' })
    vi.stubGlobal('fetch', vi.fn(async () => response()))
    const result = await getService('Petstore')
    await vi.waitFor(() => expect(result.error.value).toContain('Not Found'))
    expect(result.notFound.value).toBe(false)

    response = () => json(recordingWithPetstore)
    result.refresh()

    await vi.waitFor(() => expect(result.service.value?.name).toBe('Petstore'))
    expect(result.error.value).toBeNull()
  })
})

describe('demo dashboard getHttpOperations', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(recording), { headers: { 'Content-Type': 'application/json' } })))
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  async function operations(path: string) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    const result = useDemoDashboard().getHttpOperations('Petstore', path)
    await vi.waitFor(() => expect(result.isLoading.value).toBe(false))
    await nextTick()
    return result
  }

  it('returns the recorded operations of the path, loaded without a failure', async () => {
    const result = await operations('/pet/{petId}')

    expect(result.operations.value?.map(o => o.operationId)).toEqual(['getPetById', 'updatePet'])
    expect(result.error.value).toBeNull()
  })

  it('is empty for a path that was not recorded, so the view says so', async () => {
    expect((await operations('/unknown')).operations.value).toEqual([])
  })
})

describe('demo dashboard getEvent', () => {
  const recording = { 'event_e1': { id: 'e1', traits: { namespace: 'http' } } }

  beforeEach(() => {
    vi.resetModules()
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(recording), { headers: { 'Content-Type': 'application/json' } })))
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  async function getEvent(id: string) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    const result = useDemoDashboard().getEvent(id)
    await vi.waitFor(() => expect(result.isLoading.value).toBe(false))
    await nextTick()
    return result
  }

  it('returns the recorded event', async () => {
    const result = await getEvent('e1')

    expect(result.event.value).toEqual(recording['event_e1'])
    expect(result.notFound.value).toBe(false)
    expect(result.error.value).toBeFalsy()
  })

  it('is not found when the recording has no such event', async () => {
    const result = await getEvent('e2')

    expect(result.event.value).toBeNull()
    expect(result.notFound.value).toBe(true)
  })
})

describe('demo dashboard getMail', () => {
  const recordingWithMail = { mails: [{ service: 'Mail Testserver', data: { messageId: 'm1' } }] }

  beforeEach(() => {
    vi.resetModules()
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const json = (body: object) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })

  async function getMail(messageId: string) {
    const { useDemoDashboard } = await import('./dashboard.demo')
    return useDemoDashboard().getMail(messageId)
  }

  it('has the recorded mail', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json(recordingWithMail)))

    const result = await getMail('m1')

    await vi.waitFor(() => expect(result.mail.value?.service).toBe('Mail Testserver'))
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('has neither mail nor failure while the recording loads', async () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})))

    const result = await getMail('m1')

    expect(result.mail.value).toBeNull()
    expect(result.error.value).toBeNull()
    expect(result.notFound.value).toBe(false)
  })

  it('is not found when the recording has no such mail', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json(recordingWithMail)))

    const result = await getMail('unknown')

    await vi.waitFor(() => expect(result.notFound.value).toBe(true))
    expect(result.mail.value).toBeNull()
    expect(result.error.value).toBeNull()
  })

  it('has the error of the recording and loads it again on refresh', async () => {
    let response = () => new Response('missing', { status: 500, statusText: 'Internal Server Error' })
    vi.stubGlobal('fetch', vi.fn(async () => response()))
    const result = await getMail('m1')
    await vi.waitFor(() => expect(result.error.value).toContain('Internal Server Error'))
    expect(result.notFound.value).toBe(false)

    response = () => json(recordingWithMail)
    result.refresh()

    await vi.waitFor(() => expect(result.mail.value?.service).toBe('Mail Testserver'))
    expect(result.error.value).toBeNull()
  })
})

describe('demo dashboard configs', () => {
  beforeEach(() => vi.resetModules())
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  async function demo(answer: (url: string) => Response) {
    vi.stubGlobal('fetch', vi.fn(async (url: string) => answer(url)))
    const { useDemoDashboard } = await import('./dashboard.demo')
    return useDemoDashboard()
  }

  const json = (body: string) => new Response(body, { headers: { 'Content-Type': 'application/json' } })

  it('has the content of a recorded file as it is', async () => {
    const content = '{"openapi":"3.0.0"}'
    const dashboard = await demo(url => url.endsWith('dashboard.json')
      ? json(JSON.stringify({ configs: [{ id: '1', url: 'file:///mocks/a.json' }] }))
      : json(content))
    const configs = dashboard.getConfigs()
    await vi.waitFor(() => expect(configs.data.value).toHaveLength(1))

    const result = dashboard.getConfigData('1')

    await vi.waitFor(() => expect(result.data.value).toBe(content))
    expect(result.error.value).toBeNull()
  })

  // the files are recorded by their id: two of them can have the same name
  it('asks for the file of the id, also before the recording is loaded', async () => {
    const dashboard = await demo(url => json(url.endsWith('dashboard.json') ? '{"configs":[]}' : 'content'))

    const result = dashboard.getConfigData('1')

    await vi.waitFor(() => expect(result.data.value).toBe('content'))
    expect(vi.mocked(fetch).mock.calls.map(c => c[0])).not.toContain('/demo/')
    expect(dashboard.getConfigDataUrl('1')).toBe('/demo/1')
  })

  it('has the error of a recording that can\'t be loaded', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const dashboard = await demo(() => new Response('missing', { status: 404, statusText: 'Not Found' }))

    const configs = dashboard.getConfigs()

    await vi.waitFor(() => expect(configs.error.value).toContain('Not Found'))
    vi.restoreAllMocks()
  })
})

describe('demo dashboard system', () => {
  beforeEach(() => vi.resetModules())
  afterEach(() => vi.unstubAllGlobals())

  const memory = { go: { heap: 1, system: 2 } }
  const report = { values: [] }

  async function demo(recording: object) {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(recording), { headers: { 'Content-Type': 'application/json' } })))
    const { useDemoDashboard } = await import('./dashboard.demo')
    return useDemoDashboard()
  }

  it('has the recorded memory and startup values', async () => {
    const dashboard = await demo({ system_memory: memory, system_config: report })
    const result = dashboard.getSystemMemory()
    const config = dashboard.getSystemConfig()

    await vi.waitFor(() => expect(result.data.value).toEqual(memory))
    await vi.waitFor(() => expect(config.data.value).toEqual(report))
    expect(result.error.value).toBeNull()
    expect(result.isLoading.value).toBe(false)
  })

  it('has neither data nor failure while the recording loads', async () => {
    const dashboard = await demo({ system_memory: memory })

    const result = dashboard.getSystemMemory()

    expect(result.data.value).toBeNull()
    expect(result.isLoading.value).toBe(true)
    expect(result.error.value).toBeNull()
  })

  it('says that a recording without the answer has none', async () => {
    const dashboard = await demo({ services: [] })

    const result = dashboard.getSystemConfig()

    await vi.waitFor(() => expect(result.error.value).toBe('The recording has no such data.'))
    expect(result.data.value).toBeNull()
  })

  it('has the error of a recording that can\'t be loaded', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.stubGlobal('fetch', vi.fn(async () => new Response('missing', { status: 404, statusText: 'Not Found' })))
    const { useDemoDashboard } = await import('./dashboard.demo')

    const result = useDemoDashboard().getSystemMemory()

    await vi.waitFor(() => expect(result.error.value).toContain('Not Found'))
    expect(result.status.value).toBe(404)
    vi.restoreAllMocks()
  })
})

