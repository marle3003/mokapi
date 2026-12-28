import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import type { RouteLocationNamedRaw, Router } from 'vue-router'
import {
  fixedStores,
  isSystemRoute,
  sameSelection,
  selectionKey,
  selectionLink,
  selectionOfGroup,
  storeLabel,
  storeLink,
  systemApiLink,
  systemLabel,
  systemOverviewLink,
  systemSidesOf,
  systemStartupLink,
} from './system-sides'

// What the address asks for. The links are checked against the real route table: the address of every state has to lead
// back to the same state, also for the names that are hard to write in a path.

const route = (name: string, store?: string[]) => ({ name, params: store ? { store } : {} })

describe('systemSidesOf', () => {
  it('shows the overview of the memory on /dashboard/system', () => {
    expect(systemSidesOf(route('system'))).toEqual({ tab: 'memory', selection: { kind: 'overview' } })
  })

  it('shows the startup values on the tab Startup, which has no selection', () => {
    expect(systemSidesOf(route('systemStartup'))).toEqual({ tab: 'startup', selection: { kind: 'overview' } })
  })

  it('selects an API by its type and name, because two protocols can have the same name', () => {
    expect(systemSidesOf(route('systemStores', ['http', 'Orders']))).toEqual({ tab: 'memory', selection: { kind: 'api', type: 'http', name: 'Orders' } })
    expect(systemSidesOf(route('systemStores', ['kafka', 'Orders']))).toEqual({ tab: 'memory', selection: { kind: 'api', type: 'kafka', name: 'Orders' } })
  })

  it.each(fixedStores)('selects the stores of %s without an API', (store) => {
    expect(systemSidesOf(route('systemStores', [store]))).toEqual({ tab: 'memory', selection: { kind: 'store', store } })
  })

  it.each(fixedStores)('does not mix an API named %s up with the store of that name', (name) => {
    expect(systemSidesOf(route('systemStores', ['http', name]))).toEqual({ tab: 'memory', selection: { kind: 'api', type: 'http', name } })
  })

  it.each([
    ['no segment', []],
    ['a name that is none of the stores', ['unknown']],
    ['a type without a name', ['http', '']],
    ['more segments than type and name', ['http', 'a', 'b']],
  ])('names no store for %s', (_, store) => {
    expect(systemSidesOf(route('systemStores', store))).toEqual({ tab: 'memory', selection: { kind: 'unknown' } })
  })

  it('reads the params of a route that has them as text', () => {
    expect(systemSidesOf({ name: 'systemStores', params: { store: 'default' } })).toEqual({ tab: 'memory', selection: { kind: 'store', store: 'default' } })
  })

  it.each(['system', 'systemStartup', 'systemStores'])('treats the demo route %s-demo like the live one', (name) => {
    expect(systemSidesOf(route(`${name}-demo`, ['default']))).toEqual(systemSidesOf(route(name, ['default'])))
  })

  it('is none for a route of another view', () => {
    expect(systemSidesOf(route('jobs'))).toBeUndefined()
    expect(systemSidesOf({ name: undefined, params: {} })).toBeUndefined()
  })
})

describe('isSystemRoute', () => {
  it.each(['system', 'systemStartup', 'systemStores', 'system-demo', 'systemStartup-demo', 'systemStores-demo'])('is true for %s', (name) => {
    expect(isSystemRoute(name)).toBe(true)
  })

  it.each(['dashboard', 'systems', 'configs', undefined])('is false for %s', (name) => {
    expect(isSystemRoute(name)).toBe(false)
  })
})

describe('systemLabel', () => {
  it.each([
    [{ tab: 'memory', selection: { kind: 'overview' } }, 'System'],
    [{ tab: 'startup', selection: { kind: 'overview' } }, 'System: Startup'],
    [{ tab: 'memory', selection: { kind: 'api', type: 'kafka', name: 'Orders' } }, 'System: Orders'],
    [{ tab: 'memory', selection: { kind: 'store', store: 'default' } }, 'System: Default size'],
    [{ tab: 'memory', selection: { kind: 'store', store: 'logs' } }, 'System: Logs'],
    [{ tab: 'memory', selection: { kind: 'store', store: 'jobs' } }, 'System: Jobs'],
    [{ tab: 'memory', selection: { kind: 'store', store: 'http-client' } }, 'System: Outgoing HTTP requests'],
    [{ tab: 'memory', selection: { kind: 'store', store: 'other' } }, 'System: Events without an API'],
    [{ tab: 'memory', selection: { kind: 'unknown' } }, 'System'],
  ] as const)('names %j "%s"', (sides, label) => {
    expect(systemLabel(sides)).toBe(label)
  })
})

describe('sameSelection', () => {
  it('is true for the same API of the same protocol and the same stores', () => {
    expect(sameSelection({ kind: 'api', type: 'http', name: 'Orders' }, { kind: 'api', type: 'http', name: 'Orders' })).toBe(true)
    expect(sameSelection({ kind: 'store', store: 'jobs' }, { kind: 'store', store: 'jobs' })).toBe(true)
    expect(sameSelection({ kind: 'overview' }, { kind: 'overview' })).toBe(true)
  })

  it('is false for the API of another protocol, another name, other stores or another kind', () => {
    expect(sameSelection({ kind: 'api', type: 'http', name: 'Orders' }, { kind: 'api', type: 'kafka', name: 'Orders' })).toBe(false)
    expect(sameSelection({ kind: 'api', type: 'http', name: 'Orders' }, { kind: 'api', type: 'http', name: 'Order' })).toBe(false)
    expect(sameSelection({ kind: 'store', store: 'jobs' }, { kind: 'store', store: 'logs' })).toBe(false)
    expect(sameSelection({ kind: 'store', store: 'default' }, { kind: 'api', type: 'http', name: 'default' })).toBe(false)
    expect(sameSelection({ kind: 'overview' }, { kind: 'unknown' })).toBe(false)
  })
})

describe('selectionKey', () => {
  it('names an entry of the list, so that two APIs of the same name stay two entries', () => {
    expect(selectionKey({ kind: 'overview' })).toBe('overview')
    expect(selectionKey({ kind: 'api', type: 'http', name: 'Orders' })).not.toBe(selectionKey({ kind: 'api', type: 'kafka', name: 'Orders' }))
    expect(selectionKey({ kind: 'store', store: 'jobs' })).toBe('jobs')
  })

  it('keeps an API apart from the store of its name', () => {
    expect(selectionKey({ kind: 'api', type: 'http', name: 'default' })).not.toBe(selectionKey({ kind: 'store', store: 'default' }))
    expect(selectionKey({ kind: 'api', type: 'http', name: 'overview' })).not.toBe(selectionKey({ kind: 'overview' }))
  })
})

describe('selectionOfGroup', () => {
  it('selects the API of a protocol, and the stores without an API for the other types', () => {
    expect(selectionOfGroup({ type: 'kafka', name: 'Orders' })).toEqual({ kind: 'api', type: 'kafka', name: 'Orders' })
    expect(selectionOfGroup({ type: 'job', name: 'stock sync' })).toEqual({ kind: 'store', store: 'jobs' })
    expect(selectionOfGroup({ type: 'log' })).toEqual({ kind: 'store', store: 'logs' })
  })

  it('names the stores for the list', () => {
    expect(fixedStores.map(storeLabel)).toEqual(['Default size', 'Logs', 'Jobs', 'Outgoing HTTP requests', 'Events without an API'])
  })
})

describe('links', () => {
  let router: Router

  beforeAll(async () => {
    // the router adds the dashboard routes only for these settings
    vi.stubEnv('VITE_DASHBOARD', 'true')
    vi.stubEnv('VITE_USE_DEMO', 'true')
    vi.resetModules()
    router = (await import('@/router')).default
  })

  afterAll(() => vi.unstubAllEnvs())

  // the address as the browser holds it, and what that address shows
  const showsAt = (fullPath: string) => systemSidesOf(router.resolve(fullPath))
  function addressOf(location: RouteLocationNamedRaw) {
    const { fullPath } = router.resolve(location)
    return { fullPath, shows: showsAt(fullPath) }
  }

  it('leads to /dashboard/system and /dashboard/system/startup', () => {
    expect(addressOf(systemOverviewLink({})).fullPath).toBe('/dashboard/system')
    expect(addressOf(systemStartupLink({})).fullPath).toBe('/dashboard/system/startup')
    expect(addressOf(systemStartupLink({})).shows).toEqual(systemSidesOf(route('systemStartup')))
    expect(addressOf(systemOverviewLink({})).shows).toEqual(systemSidesOf(route('system')))
  })

  it.each(fixedStores)('has the address /dashboard/system/stores/%s for the stores of that name', (store) => {
    const { fullPath, shows } = addressOf(storeLink(store, {}))

    expect(fullPath).toBe(`/dashboard/system/stores/${store}`)
    expect(shows).toEqual({ tab: 'memory', selection: { kind: 'store', store } })
  })

  it('has type and name in the address of an API', () => {
    expect(addressOf(systemApiLink('http', 'Swagger Petstore', {})).fullPath).toBe('/dashboard/system/stores/http/Swagger%20Petstore')
  })

  it.each([
    'Swagger Petstore',
    'Orders/v2',
    'a/b/c',
    '100%',
    '%2F',
    'v1.0.3',
    'Joe\'s API: draft #2?',
    'Kunden-Schnittstelle (öffentlich)',
    'default',
    'logs',
    '.hidden',
    ' padded ',
    '=',
  ])('brings the API "%s" back from its address, also after a reload', (name) => {
    const { fullPath, shows } = addressOf(systemApiLink('mqtt', name, {}))

    expect(shows).toEqual({ tab: 'memory', selection: { kind: 'api', type: 'mqtt', name } })
    // a reload asks for the address the browser shows, and a link that was written down gives the same
    expect(showsAt(fullPath)).toEqual(shows)
  })

  it('keeps the other query parameters, such as the refresh interval', () => {
    expect(addressOf(systemApiLink('http', 'Orders', { refresh: '20' })).fullPath).toBe('/dashboard/system/stores/http/Orders?refresh=20')
    expect(addressOf(systemOverviewLink({ refresh: '20' })).fullPath).toBe('/dashboard/system?refresh=20')
    expect(addressOf(systemStartupLink({ refresh: '20' })).fullPath).toBe('/dashboard/system/startup?refresh=20')
    expect(addressOf(storeLink('default', { refresh: '20' })).fullPath).toBe('/dashboard/system/stores/default?refresh=20')
  })

  it('shows an unknown store for an address under /stores that names none', () => {
    for (const path of ['/dashboard/system/stores', '/dashboard/system/stores/unknown', '/dashboard/system/stores/http/a/b']) {
      expect(showsAt(path)?.selection).toEqual({ kind: 'unknown' })
    }
  })

  it('links to the address of any selection of the list', () => {
    expect(addressOf(selectionLink({ kind: 'overview' }, { refresh: '5' })).fullPath).toBe('/dashboard/system?refresh=5')
    expect(addressOf(selectionLink({ kind: 'api', type: 'kafka', name: 'Orders' }, {})).fullPath).toBe('/dashboard/system/stores/kafka/Orders')
    expect(addressOf(selectionLink({ kind: 'store', store: 'logs' }, {})).fullPath).toBe('/dashboard/system/stores/logs')
  })

  it('has the same routes in the demo dashboard', () => {
    for (const path of ['/dashboard-demo/system', '/dashboard-demo/system/startup', '/dashboard-demo/system/stores/default', '/dashboard-demo/system/stores/http/Swagger%20Petstore']) {
      expect(showsAt(path)).toBeDefined()
    }
    expect(showsAt('/dashboard-demo/system/stores/http/Orders%2Fv2')?.selection).toEqual({ kind: 'api', type: 'http', name: 'Orders/v2' })
  })

  describe('of a group of the event stores', () => {
    const target = (group: { type: string, name?: string }) => router.resolve(selectionLink(selectionOfGroup(group), {})).fullPath

    it.each(['http', 'kafka', 'mqtt', 'websocket', 'ldap', 'mail'])('leads an API of the protocol %s to its own address', (type) => {
      expect(target({ type, name: 'Orders' })).toBe(`/dashboard/system/stores/${type}/Orders`)
    })

    it.each([
      ['job', 'jobs'],
      ['log', 'logs'],
      ['httpClient', 'http-client'],
      ['other', 'other'],
    ])('leads the group %s, which has no API, to the stores %s', (type, store) => {
      expect(target({ type })).toBe(`/dashboard/system/stores/${store}`)
      // a job has the name of the job, the address is the same for all jobs
      expect(target({ type, name: 'stock sync' })).toBe(`/dashboard/system/stores/${store}`)
    })
  })
})
