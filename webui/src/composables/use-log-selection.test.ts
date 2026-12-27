import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, createWebHistory, type Router } from 'vue-router'

vi.mock('@/composables/use-tabs', () => ({
  useTabs: () => ({ activeId: ref(7), dashboardPathOf: (link: HTMLAnchorElement) => link.pathname + link.search + link.hash }),
}))

import { useLogSelection, useTableElement } from './use-log-selection'
import { provideLogRole, type LogRole } from './log-role'

const ids = ['a', 'b', 'c']

describe('log selection', () => {
  let router: Router
  let wrapper: VueWrapper
  let selection: ReturnType<typeof useLogSelection>
  let popoverOpen: boolean
  const closePopover = vi.fn()
  const onMoved = vi.fn()

  async function mountLog(url: string, key = 'request', popover: Partial<Parameters<typeof useLogSelection>[1]> = { popoverOpen: () => popoverOpen, closePopover }) {
    router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/start', component: { template: '<div/>' } }, { path: '/log', component: { template: '<div/>' } }] })
    await router.push('/start')
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        selection = useLogSelection(key, { ids: () => ids, onMoved, ...popover })
        return () => null
      },
    }), { global: { plugins: [router] } })
  }

  function press(key: string, init: KeyboardEventInit = {}) {
    const event = new KeyboardEvent('keydown', { key, cancelable: true, ...init })
    window.dispatchEvent(event)
    return event
  }

  beforeEach(() => {
    popoverOpen = false
    closePopover.mockClear()
    onMoved.mockClear()
  })
  afterEach(() => wrapper.unmount())

  it('reads the selected request from the address', async () => {
    await mountLog('/log?request=b')

    expect(selection.selectedId.value).toBe('b')
  })

  it('selects a message with the message key and removes a selected request', async () => {
    await mountLog('/log?request=a', 'message')

    selection.onRowClick(new MouseEvent('click'), 'b')
    await vi.waitFor(() => expect(router.currentRoute.value.query).toEqual({ message: 'b' }))

    expect(selection.selectedId.value).toBe('b')
  })

  it('selects a request and removes a selected message', async () => {
    await mountLog('/log?message=a&refresh=5')

    selection.onRowClick(new MouseEvent('click'), 'b')
    await vi.waitFor(() => expect(router.currentRoute.value.query).toEqual({ refresh: '5', request: 'b' }))
  })

  it('has no selected request while a message is selected', async () => {
    await mountLog('/log?message=a&request=b')

    expect(selection.selectedId.value).toBeUndefined()
  })

  it('drops a request shadowed by a message without a history entry', async () => {
    await mountLog('/log?message=a&request=b&refresh=5')

    await vi.waitFor(() => expect(router.currentRoute.value.query).toEqual({ message: 'a', refresh: '5' }))

    router.back()
    await vi.waitFor(() => expect(router.options.history.location).toBe('/start'))
  })

  it('keeps the message of a link with both, for the message log', async () => {
    await mountLog('/log?message=a&request=b', 'message')

    expect(selection.selectedId.value).toBe('a')
    expect(router.currentRoute.value.query).toEqual({ message: 'a', request: 'b' })
  })

  it('closes with Escape and leaves other parameters alone', async () => {
    await mountLog('/log?request=a&refresh=5')

    press('Escape')
    await vi.waitFor(() => expect(router.currentRoute.value.query).toEqual({ refresh: '5' }))
  })

  it('works without a popover', async () => {
    await mountLog('/log?request=a', 'request', {})

    press('ArrowDown')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('b'))
    press('Escape')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBeUndefined())
  })

  it('selects a request with a click, replacing the history entry and keeping other parameters', async () => {
    await mountLog('/log?refresh=5#tab-requests')

    selection.onRowClick(new MouseEvent('click'), 'b')
    await vi.waitFor(() => expect(router.currentRoute.value.query).toEqual({ refresh: '5', request: 'b' }))

    expect(router.currentRoute.value.hash).toBe('#tab-requests')
    // no history entry was added: back leaves the log
    router.back()
    await vi.waitFor(() => expect(router.options.history.location).toBe('/start'))
  })

  it('does not select with a click that opens a new tab', async () => {
    await mountLog('/log')

    selection.onRowClick(new MouseEvent('click', { ctrlKey: true }), 'b')
    selection.onRowClick(new MouseEvent('click', { metaKey: true }), 'b')
    selection.onRowClick(new MouseEvent('click', { button: 1 }), 'b')
    await nextTick()

    expect(router.currentRoute.value.query).toEqual({})
  })

  it('does not select while the user selects text', async () => {
    await mountLog('/log')
    vi.spyOn(window, 'getSelection').mockReturnValue({ toString: () => 'some text' } as Selection)

    selection.onRowClick(new MouseEvent('click'), 'b')
    await nextTick()

    expect(router.currentRoute.value.query).toEqual({})
    vi.restoreAllMocks()
  })

  it('keeps the address of the link for a plain click only in new tabs', async () => {
    await mountLog('/log')
    const plain = new MouseEvent('click', { cancelable: true })
    const ctrl = new MouseEvent('click', { cancelable: true, ctrlKey: true })

    selection.onLinkClick(plain)
    selection.onLinkClick(ctrl)

    expect(plain.defaultPrevented).toBe(true)
    expect(ctrl.defaultPrevented).toBe(false)
  })

  it('moves the selection with the arrow keys while the panel is open', async () => {
    await mountLog('/log?request=a')

    const event = press('ArrowDown')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('b'))

    expect(event.defaultPrevented).toBe(true)
    expect(onMoved).toHaveBeenCalledOnce()
  })

  it('keeps the panel open on an arrow key while the rows are not loaded yet', async () => {
    await mountLog('/log?request=a', 'request', { ids: () => [] })

    const replace = vi.spyOn(router, 'replace')
    const event = press('ArrowDown')
    await new Promise(resolve => setTimeout(resolve))

    expect(event.defaultPrevented).toBe(true)
    expect(router.currentRoute.value.query).toEqual({ request: 'a' })
    expect(replace).not.toHaveBeenCalledWith(expect.objectContaining({ query: {} }))
  })

  it('ignores other keys while the panel is open', async () => {
    await mountLog('/log?request=a')

    const event = press('a')
    await nextTick()

    expect(event.defaultPrevented).toBe(false)
    expect(router.currentRoute.value.query).toEqual({ request: 'a' })
  })

  it('closes the panel with Escape', async () => {
    await mountLog('/log?request=a')

    press('Escape')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBeUndefined())
  })

  it('closes an open popover with Escape before the panel', async () => {
    await mountLog('/log?request=a')
    popoverOpen = true

    press('Escape')
    await nextTick()

    expect(closePopover).toHaveBeenCalledOnce()
    expect(router.currentRoute.value.query.request).toBe('a')
  })

  it('ignores keys while no request is selected', async () => {
    await mountLog('/log')

    const event = press('ArrowDown')
    await nextTick()

    expect(event.defaultPrevented).toBe(false)
    expect(router.currentRoute.value.query).toEqual({})
  })

  it('stops listening to keys after the panel closed', async () => {
    await mountLog('/log?request=a')
    await router.replace('/log')
    await nextTick()

    const event = press('Escape')

    expect(event.defaultPrevented).toBe(false)
  })

  it('stops listening to keys when the log is removed', async () => {
    await mountLog('/log?request=a')
    wrapper.unmount()

    const event = press('ArrowDown')

    expect(event.defaultPrevented).toBe(false)
    wrapper = mount(defineComponent({ render: () => null }))
  })

  describe('neighbours', () => {
    it.each([
      ['a', { newer: false, older: true }],
      ['b', { newer: true, older: true }],
      ['c', { newer: true, older: false }],
      ['other', { newer: false, older: false }],
    ])('of the row %s', async (id, expected) => {
      await mountLog(`/log?request=${id}`)

      expect(selection.neighbours.value).toEqual(expected)
    })

    it('selects the newer and the older row like the arrow keys', async () => {
      await mountLog('/log?request=b')

      selection.selectNeighbour('older')
      await vi.waitFor(() => expect(selection.selectedId.value).toBe('c'))
      selection.selectNeighbour('newer')
      await vi.waitFor(() => expect(selection.selectedId.value).toBe('b'))
      expect(onMoved).toHaveBeenCalledTimes(2)
    })

    it.each([['a', 'newer'], ['c', 'older'], ['other', 'older']] as const)('does nothing without a neighbour: %s %s', async (id, direction) => {
      await mountLog(`/log?request=${id}`)

      selection.selectNeighbour(direction)
      await nextTick()

      expect(selection.selectedId.value).toBe(id)
      expect(onMoved).not.toHaveBeenCalled()
    })
  })
})

describe('useTableElement', () => {
  const Table = defineComponent({ render: () => h('table', { id: 'log' }) })

  function mountLog(shown: boolean) {
    let table!: ReturnType<typeof useTableElement>
    mount(defineComponent({
      setup() {
        table = useTableElement('table')
        return () => shown ? h(Table, { ref: 'table' }) : null
      },
    }))
    return table
  }

  it('is the table element of the component', () => {
    expect(mountLog(true).value?.id).toBe('log')
  })

  it('is null while the log shows no table', () => {
    expect(mountLog(false).value).toBeNull()
  })
})

describe('log selection in the frame of a service', () => {
  let router: Router
  let wrapper: VueWrapper
  let selection: ReturnType<typeof useLogSelection>
  let page = 1
  const rows = ref<string[]>([])
  const moved = vi.fn()

  const step = () => router.options.history.state as Record<string, unknown>

  // the history API of jsdom, like the browser: the router keeps the step before in the history state
  async function mountLog(role: LogRole | undefined, url: string) {
    window.history.replaceState(null, '', '/')
    router = createRouter({
      history: createWebHistory(),
      routes: [
        { path: '/', component: { template: '<div/>' } },
        { path: '/entry', component: { template: '<div/>' } },
        { path: '/service', component: { template: '<div/>' } },
      ],
    })
    await router.push('/')
    await router.push('/entry')
    await router.push(url)
    wrapper = mount(defineComponent({
      setup() {
        if (role) {
          provideLogRole(role)
        }
        return () => h(defineComponent({
          setup() {
            selection = useLogSelection('request', { ids: () => rows.value, onMoved: moved, page: () => page })
            return () => null
          },
        }))
      },
    }), { global: { plugins: [router] } })
  }

  function press(key: string) {
    window.dispatchEvent(new KeyboardEvent('keydown', { key, cancelable: true }))
  }

  const locationIs = (path: string) => vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(path))

  beforeEach(() => {
    page = 1
    rows.value = ['a', 'b', 'c']
    moved.mockClear()
  })
  afterEach(() => wrapper.unmount())

  describe('a log that only opens', () => {
    it('has no selection even if the address has one', async () => {
      await mountLog('opener', '/entry?request=a')

      expect(selection.selectedId.value).toBeUndefined()
    })

    it('adds a history step with the selection and Back leads to the entry', async () => {
      await mountLog('opener', '/entry')

      await selection.onRowClick(new MouseEvent('click'), 'b')
      await locationIs('/entry?request=b')

      router.back()
      await locationIs('/entry')
    })

    it('passes the page of its paging and the dashboard tab in the history state', async () => {
      page = 3
      await mountLog('opener', '/entry')

      await selection.onRowClick(new MouseEvent('click'), 'b')

      expect(step()).toMatchObject({ logPage: 3, dashboardTab: 7 })
    })

    describe('opening a row by id (openAsStep)', () => {
      it('opens the row on the page that the caller names, a view that knows better than the paging (the bars of a job)', async () => {
        page = 1
        await mountLog('opener', '/entry?refresh=5')

        await selection.openAsStep('c', 4)

        await locationIs('/entry?refresh=5&request=c')
        expect(step()).toMatchObject({ logPage: 4, dashboardTab: 7 })
      })

      it('is the page of the paging without one', async () => {
        page = 2
        await mountLog('opener', '/entry')

        await selection.openAsStep('c')

        expect(step()).toMatchObject({ logPage: 2 })
      })

      it('adds a step that Back leaves', async () => {
        await mountLog('opener', '/entry')

        await selection.openAsStep('c', 1)
        router.back()

        await locationIs('/entry')
      })
    })

    it('keeps other parameters and the hash', async () => {
      await mountLog('opener', '/entry?refresh=5#tab-requests')

      await selection.onRowClick(new MouseEvent('click'), 'b')

      await locationIs('/entry?refresh=5&request=b#tab-requests')
    })

    it('adds no step for a click that opens a new tab or selects text', async () => {
      await mountLog('opener', '/entry')

      selection.onRowClick(new MouseEvent('click', { ctrlKey: true }), 'b')
      await nextTick()

      expect(router.currentRoute.value.fullPath).toBe('/entry')
    })

    it('listens to no key', async () => {
      await mountLog('opener', '/entry?request=a')

      press('ArrowDown')
      press('Escape')
      await nextTick()

      expect(router.currentRoute.value.fullPath).toBe('/entry?request=a')
    })

    it('does not drop a selection that another log owns', async () => {
      await mountLog('opener', '/entry?message=a&request=b')
      await nextTick()

      expect(router.currentRoute.value.query).toEqual({ message: 'a', request: 'b' })
    })
  })

  describe('a log of links', () => {
    let table: HTMLTableElement

    // a row like EventTable renders it: a link in its first cell, the click handlers of the row and of the link
    function mountRow(link: boolean) {
      table = document.createElement('table')
      table.innerHTML = `<tbody><tr><td class="log-time">10:00</td><td class="log-main">${link ? '<a class="log-entry" href="/service?x=1#tab-a">GET /pet</a>' : 'GET /pet'}</td></tr></tbody>`
      document.body.append(table)
      table.querySelector('tr')!.addEventListener('click', e => selection.onRowClick(e, 'b'))
      table.querySelector('a')?.addEventListener('click', selection.onLinkClick)
      return { link: table.querySelector('a'), cell: table.querySelector<HTMLElement>('.log-time')! }
    }

    afterEach(() => table?.remove())

    it('has no selection even if the address has one', async () => {
      await mountLog('link', '/entry?request=a')

      expect(selection.selectedId.value).toBeUndefined()
    })

    it('goes to the page of the row with a click on its link, as a step in the dashboard tab', async () => {
      await mountLog('link', '/entry?request=a')

      const click = new MouseEvent('click', { bubbles: true, cancelable: true })
      mountRow(true).link!.dispatchEvent(click)

      await locationIs('/service?x=1#tab-a')
      expect(click.defaultPrevented).toBe(true)
      expect(step()).toMatchObject({ dashboardTab: 7 })
      router.back()
      await locationIs('/entry?request=a')
    })

    it('goes to the page with a click anywhere in the row', async () => {
      await mountLog('link', '/entry')

      mountRow(true).cell.click()

      await locationIs('/service?x=1#tab-a')
    })

    it('does not select the row, the address of the log stays as it is', async () => {
      await mountLog('link', '/entry')

      mountRow(true).cell.click()
      await locationIs('/service?x=1#tab-a')

      expect(router.currentRoute.value.query).toEqual({ x: '1' })
    })

    it('leaves a click that opens a new tab to the layout: no step, the link is not prevented', async () => {
      await mountLog('link', '/entry')
      const { link, cell } = mountRow(true)

      const ctrl = new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true })
      link!.dispatchEvent(ctrl)
      cell.dispatchEvent(new MouseEvent('click', { bubbles: true, metaKey: true }))
      await nextTick()

      expect(ctrl.defaultPrevented).toBe(false)
      expect(router.currentRoute.value.fullPath).toBe('/entry')
    })

    it('goes nowhere while the user selects text', async () => {
      await mountLog('link', '/entry')
      const { cell } = mountRow(true)
      getSelection()!.selectAllChildren(cell)

      cell.click()
      await nextTick()

      expect(router.currentRoute.value.fullPath).toBe('/entry')
      getSelection()!.removeAllRanges()
    })

    it('goes nowhere for a row without a page', async () => {
      await mountLog('link', '/entry')

      mountRow(false).cell.click()
      await nextTick()

      expect(router.currentRoute.value.fullPath).toBe('/entry')
    })

    it('listens to no key', async () => {
      await mountLog('link', '/entry?request=a')

      press('ArrowDown')
      press('Escape')
      await nextTick()

      expect(router.currentRoute.value.fullPath).toBe('/entry?request=a')
    })

    it('does not drop a selection that another log owns', async () => {
      await mountLog('link', '/entry?message=a&request=b')
      await nextTick()

      expect(router.currentRoute.value.query).toEqual({ message: 'a', request: 'b' })
    })
  })

  describe('a log that owns the selection', () => {
    it('replaces the step when a row is clicked, as without a role', async () => {
      await mountLog('owner', '/entry?request=a')

      await selection.onRowClick(new MouseEvent('click'), 'b')
      await locationIs('/entry?request=b')

      router.back()
      await locationIs('/entry')
    })

    it('steps through the rows with the arrow keys', async () => {
      await mountLog('owner', '/entry?request=a')

      press('ArrowDown')
      await locationIs('/entry?request=b')
    })

    describe('Escape', () => {
      it('goes back if the step before is the log without selection', async () => {
        await mountLog('owner', '/entry?request=a')

        press('Escape')
        await locationIs('/entry')

        // Back from the entry leaves it: it is in the history once
        router.back()
        await locationIs('/')
      })

      it('still goes back after stepping through the rows, which replaces the step', async () => {
        await mountLog('owner', '/entry?request=a')
        press('ArrowDown')
        await locationIs('/entry?request=b')
        press('ArrowDown')
        await locationIs('/entry?request=c')

        press('Escape')
        await locationIs('/entry')
        router.back()
        await locationIs('/')
      })

      it('replaces the step if another address is before it', async () => {
        await mountLog('owner', '/service?request=a')

        press('Escape')
        await locationIs('/service')

        router.back()
        await locationIs('/entry')
      })

      it('replaces the step after the entry was left in the address, the log stays on the service', async () => {
        await mountLog('owner', '/entry?request=a')
        // the chip of the entry was removed: the same selection on the service, the step before is still the entry
        await router.replace('/service?request=a')

        press('Escape')
        await locationIs('/service')

        router.back()
        await locationIs('/entry')
      })
    })

    it('closes with close() the same way', async () => {
      await mountLog('owner', '/entry?request=a')

      await selection.close()

      await locationIs('/entry')
      router.back()
      await locationIs('/')
    })
  })

  describe('the row of a direct link', () => {
    it('is brought into view once the rows are there, and only once', async () => {
      rows.value = []
      await mountLog('owner', '/entry?request=b')
      expect(moved).not.toHaveBeenCalled()

      rows.value = ['a', 'b', 'c']
      await vi.waitFor(() => expect(moved).toHaveBeenCalledOnce())
      await selection.onRowClick(new MouseEvent('click'), 'c')
      await locationIs('/entry?request=c')
      rows.value = ['x', 'a', 'b', 'c']
      await nextTick()

      expect(moved).toHaveBeenCalledOnce()
    })

    it('is left where it is when it is not on the page', async () => {
      await mountLog('owner', '/entry?request=zz')

      expect(moved).not.toHaveBeenCalled()
    })

    it.each([['a log that only opens', 'opener' as const], ['a log without a role', undefined]])('is not the business of %s', async (_, role) => {
      await mountLog(role, '/entry?request=b')
      await nextTick()

      expect(moved).not.toHaveBeenCalled()
    })
  })

  describe('without a role', () => {
    it('replaces the step when a row is clicked', async () => {
      await mountLog(undefined, '/entry')

      await selection.onRowClick(new MouseEvent('click'), 'b')
      await locationIs('/entry?request=b')

      router.back()
      await locationIs('/')
    })

    it('reacts to the keys', async () => {
      await mountLog(undefined, '/entry?request=a')

      press('ArrowDown')
      await locationIs('/entry?request=b')
    })
  })
})
