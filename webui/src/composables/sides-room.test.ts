import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, useTemplateRef } from 'vue'
import { isSideBySide, listWidth, sideBySideRoom, useSidesRoom } from './sides-room'

describe('isSideBySide', () => {
  it('shows both sides from 760 px', () => {
    expect(sideBySideRoom).toBe(760)
    expect(isSideBySide(760)).toBe(true)
    expect(isSideBySide(1214)).toBe(true)
  })

  it('shows one side below 760 px', () => {
    expect(isSideBySide(759)).toBe(false)
    expect(isSideBySide(390 - 56)).toBe(false)
  })
})

describe('listWidth', () => {
  it('is 38 % of the room', () => {
    expect(listWidth(1000)).toBe(380)
  })

  it('is at least 320 px, so that the tabs are not cut off at once', () => {
    expect(listWidth(760)).toBe(320)
    expect(listWidth(842)).toBe(320)
  })

  it('is at most 520 px', () => {
    expect(listWidth(1400)).toBe(520)
    expect(listWidth(1370)).toBe(520)
  })

  it('leaves the request and the response 700 px beside each other at 1550 px with an open sidebar', () => {
    // window 1550 px, activity bar 56 px, sidebar 280 px, hairline 1 px, padding of the right side 2 x 24 px
    const room = 1550 - 56 - 280
    expect(room - listWidth(room) - 1 - 48).toBeGreaterThanOrEqual(700)
  })
})

describe('useSidesRoom', () => {
  const observers: { callback: () => void, disconnect: () => void }[] = []

  afterEach(() => {
    observers.length = 0
    vi.unstubAllGlobals()
  })

  function mountRoom(width: number) {
    vi.stubGlobal('ResizeObserver', class {
      callback: () => void
      constructor(callback: () => void) {
        this.callback = callback
        observers.push(this as unknown as { callback: () => void, disconnect: () => void })
      }
      observe() {}
      disconnect() {}
    })
    const body = document.createElement('div')
    body.className = 'dashboard-body'
    Object.defineProperty(body, 'clientWidth', { configurable: true, get: () => width })
    document.body.append(body)
    let result!: ReturnType<typeof useSidesRoom>
    const wrapper = mount(defineComponent({
      setup() {
        const root = useTemplateRef<HTMLElement>('root')
        result = useSidesRoom(root)
        return () => h('div', { ref: 'root' })
      },
    }), { attachTo: body })
    return { wrapper, result, resize: (w: number) => { width = w; observers.forEach(o => o.callback()) } }
  }

  it('measures the body of the dashboard, the area right of the sidebar', async () => {
    const { wrapper, result } = mountRoom(1214)
    await nextTick()

    expect(result.room.value).toBe(1214)
    expect(result.sideBySide.value).toBe(true)
    wrapper.unmount()
  })

  it('follows a change of the width', async () => {
    const { wrapper, result, resize } = mountRoom(760)
    await nextTick()
    expect(result.sideBySide.value).toBe(true)

    resize(759)
    await nextTick()

    expect(result.room.value).toBe(759)
    expect(result.sideBySide.value).toBe(false)
    wrapper.unmount()
  })
})
