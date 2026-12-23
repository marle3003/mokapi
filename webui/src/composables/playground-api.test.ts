import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchOutput, listScripts, runScript, stopScript } from './playground-api'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

function stubFetch(response: Response) {
  const fetchStub = vi.fn().mockResolvedValue(response)
  vi.stubGlobal('fetch', fetchStub)
  return fetchStub
}

afterEach(() => vi.unstubAllGlobals())

describe('listScripts', () => {
  it('GETs the scripts of the playground', async () => {
    const scripts = [{ name: 'orders.ts', source: 'a', status: 'running' }]
    const fetchStub = stubFetch(json(scripts))

    expect(await listScripts()).toEqual(scripts)
    expect(fetchStub.mock.calls[0][0]).toBe('/api/playground/scripts')
  })

  it('throws the message of the API', async () => {
    stubFetch(json({ message: 'the playground is disabled' }, 403))

    await expect(listScripts()).rejects.toThrow('the playground is disabled')
  })
})

describe('runScript', () => {
  it('PUTs the source to the script', async () => {
    const fetchStub = stubFetch(json({ name: 'my orders.ts', source: 'x', status: 'running' }))

    await runScript('my orders.ts', 'x')

    const [url, init] = fetchStub.mock.calls[0]
    expect(url).toBe('/api/playground/scripts/my%20orders.ts')
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body)).toEqual({ source: 'x' })
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' })
  })

  it('throws the message of the API', async () => {
    stubFetch(json({ message: 'invalid name' }, 400))

    await expect(runScript('bad', '')).rejects.toThrow('invalid name')
  })
})

describe('stopScript', () => {
  it('DELETEs the script', async () => {
    const fetchStub = stubFetch(new Response(null, { status: 204 }))

    await stopScript('orders.ts')

    const [url, init] = fetchStub.mock.calls[0]
    expect(url).toBe('/api/playground/scripts/orders.ts')
    expect(init.method).toBe('DELETE')
  })

  it('throws the status when the answer has no message', async () => {
    stubFetch(new Response('', { status: 500, statusText: 'Internal Server Error' }))

    await expect(stopScript('orders.ts')).rejects.toThrow('500 Internal Server Error')
  })
})

describe('fetchOutput', () => {
  it('GETs the lines after since', async () => {
    const output = { lines: [{ seq: 4, time: 't', level: 'info', message: 'm' }], next: 4 }
    const fetchStub = stubFetch(json(output))

    expect(await fetchOutput('orders.ts', 3)).toEqual(output)
    expect(fetchStub.mock.calls[0][0]).toBe('/api/playground/scripts/orders.ts/output?since=3')
  })

  it('is undefined for a script that is not running', async () => {
    stubFetch(json({ message: 'script orders.ts is not running' }, 404))

    expect(await fetchOutput('orders.ts', 0)).toBeUndefined()
  })

  it('throws on another error', async () => {
    stubFetch(json({ message: 'forbidden' }, 403))

    await expect(fetchOutput('orders.ts', 0)).rejects.toThrow('forbidden')
  })
})
