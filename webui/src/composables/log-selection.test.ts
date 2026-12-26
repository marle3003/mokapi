import { describe, expect, it } from 'vitest'
import type { Router } from 'vue-router'
import { isPlainClick, isOnlySelectionChange, isStepBefore, openedPage, pageState, withoutSelection, adjacentId, isShadowedSelection, logKeyAction, neighbourId, selectedLogId, selectionKeys, withSelection } from './log-selection'

function keyEvent(key: string, init: KeyboardEventInit = {}, target?: Element): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })
  if (target) {
    // the target of a dispatched event is set by the browser, a plain object is enough here
    Object.defineProperty(event, 'target', { value: target })
  }
  return event
}

const open = { panelOpen: true, popoverOpen: false }

describe('log selection', () => {
  describe('selectedLogId', () => {
    it('reads the request of the query', () => {
      expect(selectedLogId({ request: 'abc' }, 'request')).toBe('abc')
    })

    it('takes the first when the key is repeated', () => {
      expect(selectedLogId({ request: ['abc', 'def'] }, 'request')).toBe('abc')
    })

    it('has no selection without a usable value', () => {
      expect(selectedLogId({}, 'request')).toBeUndefined()
      expect(selectedLogId({ request: '' }, 'request')).toBeUndefined()
      expect(selectedLogId({ request: null }, 'request')).toBeUndefined()
      expect(selectedLogId({ request: [] }, 'request')).toBeUndefined()
      expect(selectedLogId({ request: [null] }, 'request')).toBeUndefined()
    })
  })

  describe('withSelection', () => {
    it('adds the request and keeps the other parameters', () => {
      expect(withSelection({ refresh: '5' }, 'request', 'abc')).toEqual({ refresh: '5', request: 'abc' })
    })

    it('replaces the selected request', () => {
      expect(withSelection({ request: 'abc', refresh: '5' }, 'request', 'def')).toEqual({ refresh: '5', request: 'def' })
    })

    it('removes the key on close, and keeps refresh', () => {
      const result = withSelection({ request: 'abc', refresh: '5' }, 'request', undefined)

      expect(result).toEqual({ refresh: '5' })
      expect('request' in result).toBe(false)
    })

    it('does not change the given query', () => {
      const query = { request: 'abc' }

      withSelection(query, 'request', undefined)

      expect(query).toEqual({ request: 'abc' })
    })
  })

  describe('with the message key', () => {
    it('reads and sets the selected message, and ignores a selected request', () => {
      expect(selectedLogId({ message: 'abc', request: 'def' }, 'message')).toBe('abc')
      expect(selectedLogId({ request: 'def' }, 'message')).toBeUndefined()
      expect(withSelection({ refresh: '5' }, 'message', 'abc')).toEqual({ refresh: '5', message: 'abc' })
    })

    it('removes only the message key on close, and keeps refresh', () => {
      const result = withSelection({ message: 'abc', refresh: '5' }, 'message', undefined)

      expect(result).toEqual({ refresh: '5' })
      expect('message' in result).toBe(false)
    })
  })

  describe('with the job key', () => {
    it('reads and sets the selected job, and ignores a selected request', () => {
      expect(selectedLogId({ job: 'abc' }, 'job')).toBe('abc')
      expect(selectedLogId({ request: 'def' }, 'job')).toBeUndefined()
      expect(withSelection({ refresh: '5' }, 'job', 'abc')).toEqual({ refresh: '5', job: 'abc' })
    })

    it('removes the selection of the other logs when a job is selected', () => {
      expect(withSelection({ request: 'def', refresh: '5' }, 'job', 'abc')).toEqual({ refresh: '5', job: 'abc' })
    })

    it('removes only the job key on close, and keeps refresh', () => {
      const result = withSelection({ job: 'abc', refresh: '5' }, 'job', undefined)

      expect(result).toEqual({ refresh: '5' })
      expect('job' in result).toBe(false)
    })

    it('has no job while a message or request is selected', () => {
      expect(isShadowedSelection({ request: 'def', job: 'abc' }, 'job')).toBe(true)
      expect(isShadowedSelection({ job: 'abc' }, 'job')).toBe(false)
    })
  })

  describe('one selection per view', () => {
    it('lists the selection keys by priority, the message log is above the request log, the job log and the Timeline', () => {
      expect(selectionKeys).toEqual(['message', 'request', 'job', 'event'])
    })

    it('removes the other selection keys when a row is selected, and keeps refresh', () => {
      expect(withSelection({ message: 'abc', refresh: '5' }, 'request', 'def')).toEqual({ refresh: '5', request: 'def' })
      expect(withSelection({ request: 'def', refresh: '5' }, 'message', 'abc')).toEqual({ refresh: '5', message: 'abc' })
    })

    it('removes only its own key on close', () => {
      expect(withSelection({ message: 'abc', request: 'def' }, 'request', undefined)).toEqual({ message: 'abc' })
      expect(withSelection({ message: 'abc', request: 'def' }, 'message', undefined)).toEqual({ request: 'def' })
    })

    it('has no request while a message is selected, the message wins', () => {
      expect(selectedLogId({ message: 'abc', request: 'def' }, 'message')).toBe('abc')
      expect(selectedLogId({ message: 'abc', request: 'def' }, 'request')).toBeUndefined()
    })

    it('selects the request when the message has no usable value', () => {
      expect(selectedLogId({ message: '', request: 'def' }, 'request')).toBe('def')
      expect(selectedLogId({ request: 'def' }, 'request')).toBe('def')
    })

    it('knows a request that a message shadows', () => {
      expect(isShadowedSelection({ message: 'abc', request: 'def' }, 'request')).toBe(true)
      expect(isShadowedSelection({ message: 'abc', request: 'def' }, 'message')).toBe(false)
      expect(isShadowedSelection({ message: 'abc' }, 'request')).toBe(false)
      expect(isShadowedSelection({ request: 'def' }, 'request')).toBe(false)
    })

    it('does not know other keys, they are never shadowed', () => {
      expect(selectedLogId({ message: 'abc', other: 'def' }, 'other')).toBe('def')
    })
  })

  describe('neighbourId', () => {
    const ids = ['a', 'b', 'c']

    it('moves down and up', () => {
      expect(neighbourId(ids, 'b', 'down')).toBe('c')
      expect(neighbourId(ids, 'b', 'up')).toBe('a')
    })

    it('stops at the last and at the first row', () => {
      expect(neighbourId(ids, 'c', 'down')).toBe('c')
      expect(neighbourId(ids, 'a', 'up')).toBe('a')
    })

    it('selects the first row when the current request is not on the page', () => {
      expect(neighbourId(ids, 'other', 'down')).toBe('a')
      expect(neighbourId(ids, 'other', 'up')).toBe('a')
      expect(neighbourId(ids, undefined, 'down')).toBe('a')
      expect(neighbourId(ids, undefined, 'up')).toBe('a')
    })

    it('keeps the current row while the page has no rows yet', () => {
      expect(neighbourId([], 'a', 'down')).toBe('a')
      expect(neighbourId([], 'a', 'up')).toBe('a')
    })
  })

  describe('adjacentId', () => {
    const ids = ['a', 'b', 'c']

    it('is the row above or below', () => {
      expect(adjacentId(ids, 'b', 'up')).toBe('a')
      expect(adjacentId(ids, 'b', 'down')).toBe('c')
    })

    it('has none beyond the first and the last row', () => {
      expect(adjacentId(ids, 'a', 'up')).toBeUndefined()
      expect(adjacentId(ids, 'c', 'down')).toBeUndefined()
      expect(adjacentId(['a'], 'a', 'up')).toBeUndefined()
      expect(adjacentId(['a'], 'a', 'down')).toBeUndefined()
    })

    it('has none for a row that is not on the page', () => {
      expect(adjacentId(ids, 'other', 'up')).toBeUndefined()
      expect(adjacentId(ids, 'other', 'down')).toBeUndefined()
      expect(adjacentId(ids, undefined, 'down')).toBeUndefined()
      expect(adjacentId([], 'a', 'down')).toBeUndefined()
    })
  })

  describe('logKeyAction', () => {
    it('maps the arrow keys while the panel is open', () => {
      expect(logKeyAction(keyEvent('ArrowDown'), open)).toBe('down')
      expect(logKeyAction(keyEvent('ArrowUp'), open)).toBe('up')
    })

    it('closes the panel with Escape', () => {
      expect(logKeyAction(keyEvent('Escape'), open)).toBe('close-panel')
    })

    it('closes an open popover before the panel', () => {
      expect(logKeyAction(keyEvent('Escape'), { panelOpen: true, popoverOpen: true })).toBe('close-popover')
    })

    it('does nothing while the panel is closed', () => {
      const closed = { panelOpen: false, popoverOpen: false }

      expect(logKeyAction(keyEvent('ArrowDown'), closed)).toBeUndefined()
      expect(logKeyAction(keyEvent('Escape'), closed)).toBeUndefined()
    })

    it('closes an open popover while the panel is closed', () => {
      expect(logKeyAction(keyEvent('Escape'), { panelOpen: false, popoverOpen: true })).toBe('close-popover')
    })

    it('ignores a key that a list already handled', () => {
      const event = keyEvent('ArrowDown')
      event.preventDefault()

      expect(logKeyAction(event, open)).toBeUndefined()
    })

    it('ignores other keys', () => {
      expect(logKeyAction(keyEvent('a'), open)).toBeUndefined()
      expect(logKeyAction(keyEvent('Enter'), open)).toBeUndefined()
    })

    it.each(['input', 'textarea', 'select'])('ignores keys typed in a %s', (tag) => {
      const target = document.createElement(tag)

      expect(logKeyAction(keyEvent('ArrowDown', {}, target), open)).toBeUndefined()
      expect(logKeyAction(keyEvent('Escape', {}, target), { panelOpen: true, popoverOpen: true })).toBeUndefined()
    })

    it('ignores keys typed in editable content', () => {
      const target = document.createElement('div')
      target.contentEditable = 'true'
      // jsdom doesn't compute isContentEditable
      Object.defineProperty(target, 'isContentEditable', { value: true })

      expect(logKeyAction(keyEvent('ArrowDown', {}, target), open)).toBeUndefined()
    })

    it('handles keys of other elements', () => {
      expect(logKeyAction(keyEvent('ArrowDown', {}, document.createElement('button')), open)).toBe('down')
    })

    it.each(['Escape', 'ArrowDown', 'ArrowUp'])('ignores %s inside an open dialog, the keys belong to the dialog', (key) => {
      const modal = document.createElement('div')
      modal.className = 'modal'
      const button = document.createElement('button')
      modal.appendChild(button)

      expect(logKeyAction(keyEvent(key, {}, button), open)).toBeUndefined()
      expect(logKeyAction(keyEvent(key, {}, button), { panelOpen: true, popoverOpen: true })).toBeUndefined()
    })

    it('ignores keys of the dialog element itself', () => {
      const modal = document.createElement('div')
      modal.className = 'modal'

      expect(logKeyAction(keyEvent('Escape', {}, modal), open)).toBeUndefined()
    })

    it('handles keys of an element next to a dialog', () => {
      const modal = document.createElement('div')
      modal.className = 'modal'
      const sibling = document.createElement('button')
      const parent = document.createElement('div')
      parent.append(modal, sibling)

      expect(logKeyAction(keyEvent('ArrowDown', {}, sibling), open)).toBe('down')
    })

    it('handles keys without an element as target', () => {
      expect(logKeyAction(keyEvent('ArrowDown', {}), open)).toBe('down')
      expect(logKeyAction(keyEvent('Escape', {}, window as unknown as Element), open)).toBe('close-panel')
    })

    it.each(['ctrlKey', 'metaKey', 'altKey', 'shiftKey'])('ignores keys with %s', (modifier) => {
      expect(logKeyAction(keyEvent('ArrowDown', { [modifier]: true }), open)).toBeUndefined()
      expect(logKeyAction(keyEvent('Escape', { [modifier]: true }), open)).toBeUndefined()
    })

    it('ignores keys while text is composed', () => {
      expect(logKeyAction(keyEvent('Escape', { isComposing: true }), open)).toBeUndefined()
    })
  })
})

describe('isOnlySelectionChange', () => {
    const at = (query: Record<string, string>, path = '/log', hash = '') => ({ path, hash, query })

    it('is true when a row is selected, stepped to or closed', () => {
        expect(isOnlySelectionChange(at({ request: 'a' }), at({}))).toBe(true)
        expect(isOnlySelectionChange(at({ request: 'b', refresh: '1' }), at({ request: 'a', refresh: '1' }))).toBe(true)
        expect(isOnlySelectionChange(at({}), at({ job: 'a' }))).toBe(true)
    })

    it('is false for another page, anchor or parameter', () => {
        expect(isOnlySelectionChange(at({ request: 'a' }, '/other'), at({}))).toBe(false)
        expect(isOnlySelectionChange(at({ request: 'a' }, '/log', '#x'), at({}))).toBe(false)
        expect(isOnlySelectionChange(at({ request: 'a', refresh: '1' }), at({}))).toBe(false)
        expect(isOnlySelectionChange(at({}), at({}))).toBe(false)
    })
})

describe('withoutSelection', () => {
  it('removes the selection of every log and keeps other parameters', () => {
    expect(withoutSelection({ request: 'a', message: 'b', job: 'c', event: 'd', refresh: '5' })).toEqual({ refresh: '5' })
  })
})

// a router whose history state is as the browser keeps it
function routerWith(state: unknown, base = ''): Router {
  return {
    options: { history: { state } },
    resolve: (to: unknown) => ({ fullPath: base + (typeof to === 'string' ? to : toPath(to as { query?: Record<string, string>, hash?: string })) }),
  } as unknown as Router
}

function toPath({ query = {}, hash = '' }: { query?: Record<string, string>, hash?: string }) {
  const search = new URLSearchParams(query).toString()
  return `/pet${search ? `?${search}` : ''}${hash}`
}

describe('isStepBefore', () => {
  it('is true if the step before is the target', () => {
    expect(isStepBefore(routerWith({ back: '/pet' }), { query: {} })).toBe(true)
  })

  it('is false for another step before, for none and for a history without state', () => {
    expect(isStepBefore(routerWith({ back: '/store' }), { query: {} })).toBe(false)
    expect(isStepBefore(routerWith({ back: null }), { query: {} })).toBe(false)
    expect(isStepBefore(routerWith(null), { query: {} })).toBe(false)
    expect(isStepBefore(routerWith({}), { query: {} })).toBe(false)
  })
})

describe('openedPage', () => {
  it('is the page that the click passed if the user came from the log without selection', () => {
    expect(openedPage(routerWith({ back: '/pet', ...pageState(3) }), { request: 'a' }, '')).toBe(3)
  })

  it('keeps the other parameters and the hash of the place', () => {
    expect(openedPage(routerWith({ back: '/pet?refresh=5#tab-requests', ...pageState(2) }), { request: 'a', refresh: '5' }, '#tab-requests')).toBe(2)
  })

  it('is none once the log shows another place than the one the user came from', () => {
    expect(openedPage(routerWith({ back: '/pet/x', ...pageState(3) }), { request: 'a' }, '')).toBeUndefined()
  })

  it.each([undefined, 0, -1, '2', NaN])('is none for the page %s', (page) => {
    expect(openedPage(routerWith({ back: '/pet', logPage: page }), { request: 'a' }, '')).toBeUndefined()
  })
})

describe('isPlainClick', () => {
  const click = (init: MouseEventInit) => new MouseEvent('click', { button: 0, ...init })

  it('is the primary button without a modifier', () => {
    expect(isPlainClick(click({}))).toBe(true)
  })

  it.each([
    ['Ctrl', { ctrlKey: true }], ['Cmd', { metaKey: true }], ['Shift', { shiftKey: true }], ['Alt', { altKey: true }], ['the middle button', { button: 1 }],
  ])('is not a click with %s, which opens a new tab', (_, init) => {
    expect(isPlainClick(click(init))).toBe(false)
  })
})
