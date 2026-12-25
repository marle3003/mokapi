import { describe, expect, it } from 'vitest'
import {
  activateTab,
  closeTab,
  emptyTabs,
  endpointMethod,
  maxTabs,
  openTab,
  restoreTabs,
  showPath,
  tabIdentity,
  tabTarget,
  viewKey,
  tabTitle,
  type TabsState,
} from './dashboard-tabs'

// opens every path in its own tab; the last one is active
function withTabs(...paths: string[]): TabsState {
  return paths.reduce((state, path) => openTab(state, path), emptyTabs())
}

function tabPaths(state: TabsState): string[] {
  return state.tabs.map(t => t.path)
}

function activePath(state: TabsState): string | undefined {
  return state.tabs.find(t => t.id === state.active)?.path
}

function idOf(state: TabsState, index: number): number {
  return state.tabs[index].id
}

describe('dashboard tabs', () => {
  describe('openTab', () => {
    it('adds the path as a new active tab', () => {
      const state = openTab(withTabs('/dashboard'), '/dashboard/configs')

      expect(tabPaths(state)).toEqual(['/dashboard', '/dashboard/configs'])
      expect(activePath(state)).toBe('/dashboard/configs')
    })

    it('opens another tab for a path that is already open', () => {
      const state = openTab(withTabs('/dashboard', '/dashboard/configs'), '/dashboard')

      expect(tabPaths(state)).toEqual(['/dashboard', '/dashboard/configs', '/dashboard'])
      expect(state.active).toBe(idOf(state, 2))
    })

    it('gives every tab its own id', () => {
      const state = withTabs('/a', '/a', '/a')

      expect(new Set(state.tabs.map(t => t.id)).size).toBe(3)
    })

    it('never reuses the id of an open tab after other tabs were closed', () => {
      let state = withTabs('/a', '/b', '/c')
      state = closeTab(state, idOf(state, 1))

      state = openTab(state, '/d')

      expect(new Set(state.tabs.map(t => t.id)).size).toBe(3)
    })

    it('evicts the least recently active tab when the limit is reached', () => {
      const paths = Array.from({ length: maxTabs }, (_, i) => `/dashboard/http/services/s${i}`)
      let state = withTabs(...paths)
      state = activateTab(state, idOf(state, 0)) // s0 is now the most recent, s1 the least recent

      state = openTab(state, '/dashboard/configs')

      expect(tabPaths(state)).toHaveLength(maxTabs)
      expect(tabPaths(state)).not.toContain(paths[1])
      expect(tabPaths(state)).toContain(paths[0])
      expect(activePath(state)).toBe('/dashboard/configs')
    })

    it('evicts tabs until the new one fits into the row', () => {
      const state = openTab(withTabs('/a', '/b', '/c', '/d'), '/e', 3)

      expect(tabPaths(state)).toEqual(['/c', '/d', '/e'])
      expect(activePath(state)).toBe('/e')
    })

    it('keeps at least the new tab when nothing fits', () => {
      const state = openTab(withTabs('/a', '/b'), '/c', 0)

      expect(tabPaths(state)).toEqual(['/c'])
    })

    it('stores the path without the selected request', () => {
      const state = openTab(emptyTabs(), '/dashboard/http/log?request=abc')

      expect(tabPaths(state)).toEqual(['/dashboard/http/log'])
    })

    it('stores the path without the refresh query', () => {
      const state = openTab(emptyTabs(), '/dashboard/http?refresh=20&name=a')

      expect(tabPaths(state)).toEqual(['/dashboard/http?name=a'])
    })
  })

  describe('activateTab', () => {
    it('makes the tab active and the most recently active one', () => {
      let state = withTabs('/a', '/b', '/c')

      state = activateTab(state, idOf(state, 0))

      expect(activePath(state)).toBe('/a')
      expect(state.tabs[0].lastActive).toBeGreaterThan(state.tabs[2].lastActive)
    })

    it('ignores an id that is not open', () => {
      const state = withTabs('/a', '/b')

      expect(activateTab(state, 999)).toEqual(state)
    })
  })

  describe('showPath', () => {
    it('replaces the active tab in place', () => {
      let state = withTabs('/a', '/b', '/c')
      state = activateTab(state, idOf(state, 1))
      const id = state.active

      state = showPath(state, '/x')

      expect(tabPaths(state)).toEqual(['/a', '/x', '/c'])
      expect(state.active).toBe(id)
    })

    it('activates the open tab of the target instead', () => {
      const state = showPath(withTabs('/a', '/b', '/c'), '/a')

      expect(tabPaths(state)).toEqual(['/a', '/b', '/c'])
      expect(activePath(state)).toBe('/a')
    })

    it('does nothing to the other tabs when the target is the active tab', () => {
      const before = withTabs('/a', '/b')

      const state = showPath(before, '/b?refresh=10')

      expect(tabPaths(state)).toEqual(['/a', '/b'])
      expect(state.active).toBe(before.active)
    })

    it('keeps the active tab when it already shows the path, although another tab does too', () => {
      let state = withTabs('/a', '/b', '/a')
      state = activateTab(state, idOf(state, 2))
      state = activateTab(state, idOf(state, 1))
      state = activateTab(state, idOf(state, 2))

      state = showPath(state, '/a')

      expect(state.active).toBe(idOf(state, 2))
    })

    it('activates the most recently active of several tabs with the path', () => {
      let state = withTabs('/a', '/b', '/a', '/c')
      state = activateTab(state, idOf(state, 0))
      state = activateTab(state, idOf(state, 2)) // the second /a was active more recently
      state = activateTab(state, idOf(state, 3))

      state = showPath(state, '/a')

      expect(state.active).toBe(idOf(state, 2))
      expect(tabPaths(state)).toEqual(['/a', '/b', '/a', '/c'])
    })

    it('opens the first tab when there is none', () => {
      const state = showPath(emptyTabs(), '/a')

      expect(tabPaths(state)).toEqual(['/a'])
      expect(activePath(state)).toBe('/a')
    })

    it('replaces an active tab that is not a tab anymore by opening a new one', () => {
      const state = showPath({ tabs: [{ id: 1, path: '/a', lastActive: 1 }], active: 99 }, '/b')

      expect(tabPaths(state)).toEqual(['/a', '/b'])
    })
  })

  describe('returning to a tab with a sub tab of its view', () => {
    const service = '/dashboard/http/services/Petstore'
    const requests = '#tab-requests'

    function targetOf(state: TabsState, index: number): string {
      return tabTarget(state.tabs[index])
    }

    it('leads back to the sub tab that was selected when another tab is opened', () => {
      let state = showPath(emptyTabs(), service)
      state = showPath(state, `${service}${requests}`)

      state = openTab(state, `${service}/paths/pet`)

      expect(targetOf(state, 0)).toBe(`${service}${requests}`)
    })

    it('leads back to the sub tab, not to the selected row, when another tab is activated', () => {
      let state = withTabs('/dashboard', service)
      state = showPath(state, `${service}?request=abc${requests}`)

      state = showPath(state, '/dashboard')

      expect(targetOf(state, 1)).toBe(`${service}${requests}`)
    })

    it('keeps the identity of the tab when only the sub tab changes', () => {
      let state = showPath(emptyTabs(), service)

      state = showPath(state, `${service}${requests}`)

      expect(tabPaths(state)).toEqual([service])
      expect(state.tabs).toHaveLength(1)
    })

    it('forgets the sub tab when the view is shown without one', () => {
      let state = showPath(showPath(emptyTabs(), service), `${service}${requests}`)

      state = showPath(state, service)

      expect(targetOf(state, 0)).toBe(service)
    })

    it('records the sub tab of a tab opened with it, also with Ctrl+click', () => {
      const state = openTab(withTabs('/dashboard'), `${service}${requests}`)

      expect(targetOf(state, 1)).toBe(`${service}${requests}`)
    })

    it('records the sub tab when the path takes the place of the active tab', () => {
      const state = showPath(withTabs('/dashboard'), `${service}${requests}`)

      expect(tabPaths(state)).toEqual([service])
      expect(targetOf(state, 0)).toBe(`${service}${requests}`)
    })

    it('records the new sub tab when the URL activates a tab that is open with another sub tab', () => {
      let state = showPath(emptyTabs(), `${service}${requests}`)
      state = openTab(state, '/dashboard')

      state = showPath(state, `${service}#tab-servers`)

      expect(state.active).toBe(idOf(state, 0))
      expect(targetOf(state, 0)).toBe(`${service}#tab-servers`)
    })

    it('leads to the neighbor with its sub tab when the active tab is closed', () => {
      let state = showPath(emptyTabs(), `${service}${requests}`)
      state = openTab(state, '/dashboard')

      state = closeTab(state, idOf(state, 1))

      expect(state.active).toBe(idOf(state, 0))
      expect(targetOf(state, 0)).toBe(`${service}${requests}`)
    })

    it('restores the sub tab of saved tabs', () => {
      const saved = showPath(showPath(emptyTabs(), service), `${service}${requests}`)

      const state = restoreTabs(JSON.parse(JSON.stringify(saved)), '/dashboard')

      expect(targetOf(state, 0)).toBe(`${service}${requests}`)
    })

    it('restores saved tabs without a sub tab as before', () => {
      const saved = { tabs: [{ id: 1, path: service, lastActive: 1 }], active: 1 }

      const state = restoreTabs(saved, service)

      expect(targetOf(state, 0)).toBe(service)
    })

    it('records the sub tab of the URL when a saved tab shows the page', () => {
      const saved = { tabs: [{ id: 1, path: service, lastActive: 1 }, { id: 2, path: '/dashboard', lastActive: 2 }], active: 2 }

      const state = restoreTabs(saved, `${service}${requests}`)

      expect(state.active).toBe(1)
      expect(targetOf(state, 0)).toBe(`${service}${requests}`)
    })

    it('forgets the saved sub tab when the URL shows the page without one', () => {
      const saved = { tabs: [{ id: 1, path: service, hash: requests, lastActive: 1 }], active: 1 }

      const state = restoreTabs(saved, service)

      expect(targetOf(state, 0)).toBe(service)
    })

    it('ignores a saved sub tab that is not text', () => {
      const saved = { tabs: [{ id: 1, path: service, hash: 5, lastActive: 1 }], active: 1 }

      const state = restoreTabs(saved, service)

      expect(targetOf(state, 0)).toBe(service)
    })
  })

  describe('closeTab', () => {
    it('activates the left neighbor when the active tab is closed', () => {
      let state = withTabs('/a', '/b', '/c')

      state = closeTab(state, idOf(state, 2))

      expect(tabPaths(state)).toEqual(['/a', '/b'])
      expect(activePath(state)).toBe('/b')
    })

    it('activates the right neighbor when the first tab is closed', () => {
      let state = withTabs('/a', '/b', '/c')
      state = activateTab(state, idOf(state, 0))

      state = closeTab(state, idOf(state, 0))

      expect(tabPaths(state)).toEqual(['/b', '/c'])
      expect(activePath(state)).toBe('/b')
    })

    it('keeps the active tab when another tab is closed', () => {
      let state = withTabs('/a', '/b', '/c')

      state = closeTab(state, idOf(state, 0))

      expect(tabPaths(state)).toEqual(['/b', '/c'])
      expect(activePath(state)).toBe('/c')
    })

    it('closes only the tab with the id when several tabs show the path', () => {
      let state = withTabs('/a', '/b', '/a')
      const first = idOf(state, 0)

      state = closeTab(state, idOf(state, 2))

      expect(tabPaths(state)).toEqual(['/a', '/b'])
      expect(state.tabs[0].id).toBe(first)
      expect(activePath(state)).toBe('/b')
    })

    it('leaves no active tab when the last tab is closed', () => {
      let state = withTabs('/a')

      state = closeTab(state, idOf(state, 0))

      expect(tabPaths(state)).toEqual([])
      expect(state.active).toBeNull()
    })

    it('opens the fallback path as the only tab when the last tab is closed', () => {
      let state = withTabs('/dashboard')

      state = closeTab(state, idOf(state, 0), '/dashboard')

      expect(tabPaths(state)).toEqual(['/dashboard'])
      expect(activePath(state)).toBe('/dashboard')
    })

    it('does not open the fallback path while other tabs are left', () => {
      let state = withTabs('/a', '/b')

      state = closeTab(state, idOf(state, 1), '/dashboard')

      expect(tabPaths(state)).toEqual(['/a'])
    })

    it('ignores an id that is not open', () => {
      const state = withTabs('/a', '/b')

      expect(closeTab(state, 999)).toEqual(state)
    })
  })

  describe('restoreTabs', () => {
    it('restores the saved tabs and the active tab', () => {
      let saved = withTabs('/a', '/b')
      saved = activateTab(saved, idOf(saved, 0))

      const state = restoreTabs(saved, '/a')

      expect(tabPaths(state)).toEqual(['/a', '/b'])
      expect(activePath(state)).toBe('/a')
    })

    it('adds the URL as an additional tab and activates it', () => {
      const state = restoreTabs(withTabs('/a', '/b'), '/c')

      expect(tabPaths(state)).toEqual(['/a', '/b', '/c'])
      expect(activePath(state)).toBe('/c')
    })

    it('activates the tab of the URL when it is already open', () => {
      const state = restoreTabs(withTabs('/a', '/b'), '/a?refresh=20')

      expect(tabPaths(state)).toEqual(['/a', '/b'])
      expect(activePath(state)).toBe('/a')
    })

    it('keeps duplicate tabs and activates the most recently active one for the URL', () => {
      let saved = withTabs('/a', '/b', '/a', '/c')
      saved = activateTab(saved, idOf(saved, 2))
      saved = activateTab(saved, idOf(saved, 3))

      const state = restoreTabs(saved, '/a')

      expect(tabPaths(state)).toEqual(['/a', '/b', '/a', '/c'])
      expect(state.active).toBe(idOf(saved, 2))
    })

    it('starts with the URL when nothing was saved', () => {
      const state = restoreTabs(undefined, '/a')

      expect(tabPaths(state)).toEqual(['/a'])
      expect(activePath(state)).toBe('/a')
    })

    it.each([
      ['a string', 'classic'],
      ['no tabs array', { active: 1 }],
      ['tabs that are no objects', { tabs: ['/a'], active: 1 }],
    ])('starts with the URL when the saved value is %s', (_, saved) => {
      const state = restoreTabs(saved as unknown as TabsState, '/b')

      expect(tabPaths(state)).toEqual(['/b'])
    })

    it('evicts the least recently active tab when the URL does not fit', () => {
      const state = restoreTabs(withTabs('/a', '/b', '/c'), '/d', 3)

      expect(tabPaths(state)).toEqual(['/b', '/c', '/d'])
    })

    describe('tabs saved without ids (earlier format, the active tab is a path)', () => {
      const saved = {
        tabs: [{ path: '/a', lastActive: 1 }, { path: '/b', lastActive: 3 }, { path: '/c', lastActive: 2 }],
        active: '/b',
      } as unknown as TabsState

      it('restores the tabs with new ids and keeps the active tab', () => {
        const state = restoreTabs(saved, '/b')

        expect(tabPaths(state)).toEqual(['/a', '/b', '/c'])
        expect(new Set(state.tabs.map(t => t.id)).size).toBe(3)
        expect(activePath(state)).toBe('/b')
      })

      it('keeps the order of last activity', () => {
        const state = restoreTabs(saved, '/c')
        const [a, b, c] = state.tabs

        expect(b.lastActive).toBeLessThan(c.lastActive)
        expect(a.lastActive).toBeLessThan(b.lastActive)
      })

      it('opens new tabs with an id none of the restored tabs has', () => {
        const state = restoreTabs(saved, '/d')

        expect(new Set(state.tabs.map(t => t.id)).size).toBe(4)
      })
    })

    it('gives unique ids to saved tabs that share an id', () => {
      const saved = {
        tabs: [{ id: 1, path: '/a', lastActive: 1 }, { id: 1, path: '/b', lastActive: 2 }],
        active: 1,
      }

      const state = restoreTabs(saved, '/b')

      expect(new Set(state.tabs.map(t => t.id)).size).toBe(2)
      expect(activePath(state)).toBe('/b')
    })
  })

  describe('restoreTabs with the start URL', () => {
    const start = '/dashboard'

    it('shows the tab that was active last time and adds no tab', () => {
      const saved = withTabs('/dashboard', '/a', '/b')

      const state = restoreTabs(saved, '/dashboard', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/b'])
      expect(activePath(state)).toBe('/b')
    })

    it.each(['/dashboard?refresh=20', '/dashboard#tab'])('treats %s as the start URL', (url) => {
      const state = restoreTabs(withTabs('/dashboard', '/a', '/b'), url, maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/b'])
      expect(activePath(state)).toBe('/b')
    })

    it('does not activate an open Overview that was not active', () => {
      const saved = withTabs('/dashboard', '/a', '/b')

      const state = restoreTabs(saved, '/dashboard', maxTabs, start)

      expect(state).toEqual(saved)
    })

    it.each([
      ['an active id that matches no tab', 'missing'],
      ['no active tab', null],
    ])('shows the most recently active tab with %s', (_, active) => {
      const saved = { ...withTabs('/dashboard', '/a', '/b'), active }
      saved.tabs = [saved.tabs[0], { ...saved.tabs[1], lastActive: 5 }, saved.tabs[2]]

      const state = restoreTabs(saved, '/dashboard', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/b'])
      expect(activePath(state)).toBe('/a')
    })

    it('shows the most recently active tab of the earlier format without ids', () => {
      const saved = {
        tabs: [{ path: '/dashboard', lastActive: 1 }, { path: '/a', lastActive: 3 }, { path: '/b', lastActive: 2 }],
        active: 'missing',
      }

      const state = restoreTabs(saved, '/dashboard', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/b'])
      expect(activePath(state)).toBe('/a')
    })

    it.each([
      ['nothing saved', undefined],
      ['garbage', 'classic'],
      ['no tabs', { tabs: [], active: null }],
    ])('opens the Overview when %s was saved', (_, saved) => {
      const state = restoreTabs(saved, '/dashboard', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard'])
      expect(activePath(state)).toBe('/dashboard')
    })

    it('adds another URL as a tab and activates it', () => {
      const state = restoreTabs(withTabs('/dashboard', '/a'), '/c', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/c'])
      expect(activePath(state)).toBe('/c')
    })

    it('activates the open tab of another URL', () => {
      const state = restoreTabs(withTabs('/dashboard', '/a', '/b'), '/a', maxTabs, start)

      expect(tabPaths(state)).toEqual(['/dashboard', '/a', '/b'])
      expect(activePath(state)).toBe('/a')
    })

    it('uses the start path of the demo dashboard', () => {
      const demo = '/dashboard-demo'
      const saved = withTabs('/dashboard-demo', '/dashboard-demo/a', '/dashboard-demo/b')

      expect(restoreTabs(saved, '/dashboard-demo', maxTabs, demo)).toEqual(saved)
      expect(tabPaths(restoreTabs(saved, '/dashboard', maxTabs, demo))).toEqual([...tabPaths(saved), '/dashboard'])
    })
  })

  describe('tabIdentity', () => {
    it('removes the refresh query and keeps other parameters', () => {
      expect(tabIdentity('/dashboard/configs?refresh=20')).toBe('/dashboard/configs')
      expect(tabIdentity('/dashboard/configs?a=1&refresh=20&b=2')).toBe('/dashboard/configs?a=1&b=2')
      expect(tabIdentity('/dashboard/configs')).toBe('/dashboard/configs')
    })

    it('removes the selected request like the refresh query', () => {
      expect(tabIdentity('/dashboard/http/log?request=abc')).toBe('/dashboard/http/log')
      expect(tabIdentity('/dashboard/http/log?a=1&request=abc&refresh=5&b=2')).toBe('/dashboard/http/log?a=1&b=2')
      expect(tabIdentity('/dashboard/http/log?request=abc#tab-requests')).toBe('/dashboard/http/log')
    })

    it('removes the selected Kafka message like the selected request', () => {
      expect(tabIdentity('/dashboard/kafka/log?message=abc')).toBe('/dashboard/kafka/log')
      expect(tabIdentity('/dashboard/kafka/log?a=1&message=abc&refresh=5&b=2')).toBe('/dashboard/kafka/log?a=1&b=2')
    })

    it('removes the selected job like the selected request', () => {
      expect(tabIdentity('/dashboard/jobs?job=abc')).toBe('/dashboard/jobs')
      expect(tabIdentity('/dashboard/jobs?a=1&job=abc&refresh=5&b=2')).toBe('/dashboard/jobs?a=1&b=2')
    })

    it('removes the selected Faker node like the selected request', () => {
      expect(tabIdentity('/dashboard/faker?node=/person/email')).toBe('/dashboard/faker')
      expect(tabIdentity('/dashboard/faker?a=1&node=/email&refresh=5&b=2')).toBe('/dashboard/faker?a=1&b=2')
    })

    it('ignores the selected event, so the Timeline keeps one tab', () => {
      expect(tabIdentity('/dashboard/timeline?event=abc&refresh=5')).toBe('/dashboard/timeline')
    })

    it('keeps a parameter that only starts with a view-state name', () => {
      expect(tabIdentity('/dashboard/search?requests=1&refreshing=2')).toBe('/dashboard/search?requests=1&refreshing=2')
    })

    it('ignores the hash of a sub tab', () => {
      expect(tabIdentity('/dashboard/configs?refresh=20#tab-servers')).toBe('/dashboard/configs')
      expect(tabIdentity('/dashboard/configs?a=1#tab-servers')).toBe('/dashboard/configs?a=1')
    })
  })

  describe('viewKey', () => {
    it('stays the same when a request is selected, so the view stays mounted', () => {
      expect(viewKey('/dashboard/http/log?request=abc')).toBe('/dashboard/http/log')
      expect(viewKey('/dashboard/http/log?request=abc&refresh=5')).toBe('/dashboard/http/log?refresh=5')
      expect(viewKey('/dashboard/http/log?a=1&request=abc&b=2')).toBe('/dashboard/http/log?a=1&b=2')
    })

    it('stays the same when a Kafka message is selected', () => {
      expect(viewKey('/dashboard/kafka/log?message=abc')).toBe('/dashboard/kafka/log')
      expect(viewKey('/dashboard/kafka/log?message=abc&refresh=5')).toBe('/dashboard/kafka/log?refresh=5')
      expect(viewKey('/dashboard/kafka/log?a=1&message=abc&b=2')).toBe('/dashboard/kafka/log?a=1&b=2')
    })

    it('stays the same when a job is selected', () => {
      expect(viewKey('/dashboard/jobs?job=abc')).toBe('/dashboard/jobs')
      expect(viewKey('/dashboard/jobs?job=abc&refresh=5')).toBe('/dashboard/jobs?refresh=5')
      expect(viewKey('/dashboard/jobs?a=1&job=abc&b=2')).toBe('/dashboard/jobs?a=1&b=2')
    })

    it('stays the same when an event is selected, so filter and pause of the Timeline stay', () => {
      expect(viewKey('/dashboard/timeline?event=abc')).toBe('/dashboard/timeline')
      expect(viewKey('/dashboard/timeline?event=abc&refresh=5')).toBe('/dashboard/timeline?refresh=5')
    })

    it('stays the same when a Faker node is selected, so filter and playground stay', () => {
      expect(viewKey('/dashboard/faker?node=/person/email')).toBe('/dashboard/faker')
      expect(viewKey('/dashboard/faker?node=/email&refresh=5')).toBe('/dashboard/faker?refresh=5')
    })

    it('still changes with the refresh interval and the hash', () => {
      expect(viewKey('/dashboard/configs?refresh=20')).toBe('/dashboard/configs?refresh=20')
      expect(viewKey('/dashboard/configs?request=abc#tab-servers')).toBe('/dashboard/configs#tab-servers')
    })

    it('keeps a parameter that only starts with request', () => {
      expect(viewKey('/dashboard/search?requests=1&messages=2')).toBe('/dashboard/search?requests=1&messages=2')
    })

    describe('HTTP path and operations', () => {
      const path = '/dashboard/http/services/Petstore/paths'

      it('is the same for a path and each of its operations, so the view stays mounted and keeps its scroll position', () => {
        expect(viewKey(`${path}/pet`)).toBe(viewKey(`${path}/pet/post`))
        expect(viewKey(`${path}/pet`)).toBe(viewKey(`${path}/pet/get`))
        expect(viewKey(`${path}/pet/%7BpetId%7D/delete`)).toBe(viewKey(`${path}/pet/%7BpetId%7D`))
      })

      it('knows every method of the dashboard', () => {
        for (const method of ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query']) {
          expect(viewKey(`${path}/pet/${method}`)).toBe(`${path}/pet`)
        }
      })

      it('differs for another path', () => {
        expect(viewKey(`${path}/pet`)).not.toBe(viewKey(`${path}/store`))
        expect(viewKey(`${path}/pet/post`)).not.toBe(viewKey(`${path}/store/post`))
        expect(viewKey(`${path}/pet`)).not.toBe(viewKey(`${path}/pet/%7BpetId%7D`))
      })

      it('differs for another service', () => {
        expect(viewKey(`${path}/pet/get`)).not.toBe(viewKey('/dashboard/http/services/Books/paths/pet/get'))
      })

      it('differs for a webhook with the same name and for each method of a webhook', () => {
        const webhook = '/dashboard/http/services/Petstore/webhooks'
        expect(viewKey(`${webhook}/pet/post`)).not.toBe(viewKey(`${path}/pet`))
        expect(viewKey(`${webhook}/newPet/post`)).not.toBe(viewKey(`${webhook}/newPet/get`))
      })

      it('removes only the last segment, so a path that has a method name inside stays apart', () => {
        expect(viewKey(`${path}/pet/post/get`)).toBe(`${path}/pet/post`)
        expect(viewKey(`${path}/pet/post/get`)).not.toBe(viewKey(`${path}/pet`))
      })

      it('keeps the method of other routes that happen to end in a method name', () => {
        expect(viewKey(`${path}/get`)).toBe(`${path}/get`)
        expect(viewKey('/dashboard/http/services/Petstore/paths')).toBe('/dashboard/http/services/Petstore/paths')
        expect(viewKey('/dashboard/kafka/services/Orders/topics/get')).toBe('/dashboard/kafka/services/Orders/topics/get')
        expect(viewKey('/dashboard/http/services/get')).toBe('/dashboard/http/services/get')
      })

      it('still follows the refresh interval and ignores the selected request', () => {
        expect(viewKey(`${path}/pet/post?refresh=5&request=abc`)).toBe(`${path}/pet?refresh=5`)
        expect(viewKey(`${path}/pet/post#L3`)).toBe(`${path}/pet#L3`)
      })

      it('is the same in the demo dashboard', () => {
        expect(viewKey('/dashboard-demo/http/services/Petstore/paths/pet/post')).toBe('/dashboard-demo/http/services/Petstore/paths/pet')
      })
    })
  })

  describe('tabTitle', () => {
    it('removes the Dashboard prefix', () => {
      expect(tabTitle('Dashboard - HTTP Endpoint – Petstore/pet')).toBe('HTTP Endpoint – Petstore/pet')
    })

    it('shows the plain Dashboard title as Overview', () => {
      expect(tabTitle('Dashboard')).toBe('Overview')
    })

    it('keeps a title without the prefix', () => {
      expect(tabTitle('Mokapi')).toBe('Mokapi')
    })
  })

  describe('endpointMethod', () => {
    it('is the last segment of an endpoint when it is an HTTP method', () => {
      expect(endpointMethod(['pet', '{petId}', 'get'])).toBe('get')
    })

    it('is undefined for a path without operation', () => {
      expect(endpointMethod(['pet', '{petId}'])).toBeUndefined()
    })

    it('is undefined for a single segment', () => {
      expect(endpointMethod(['get'])).toBeUndefined()
      expect(endpointMethod(undefined)).toBeUndefined()
    })
  })
})
