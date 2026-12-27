import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, useTemplateRef, type Ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useEntryFocus } from './use-entry-focus'

describe('useEntryFocus', () => {
  let wrapper: VueWrapper
  const scrollTop = ref<number | undefined>()
  const focused = ref<string | undefined>()
  const current = ref<string | undefined>()
  let focus: ReturnType<typeof useEntryFocus>

  // a scroll area with three links, the one of `tabStop` is the stop of the Tab key
  function mountList(options: { scrollTop?: number, focused?: string, current?: string } = {}) {
    scrollTop.value = options.scrollTop
    focused.value = options.focused
    current.value = options.current
    wrapper = mount(defineComponent({
      setup() {
        const scroller = useTemplateRef<HTMLElement>('scroller')
        focus = useEntryFocus(scroller, scrollTop as Ref<number | undefined>, focused, () => current.value)
        return () => h('div', { ref: 'scroller', onKeydown: focus.onKeydown, onFocusout: focus.onFocusout, onScroll: focus.onScroll },
          ['a', 'b', 'c'].map(key => h('a', {
            class: 'entry-link', href: '#', 'data-entry': key, tabindex: key === 'b' ? 0 : -1,
            'aria-current': key === current.value ? 'page' : undefined,
          })))
      },
    }), { attachTo: document.body })
  }

  const links = () => wrapper.findAll<HTMLElement>('a.entry-link').map(l => l.element)
  const key = (target: Element, name: string, init: KeyboardEventInit = {}) =>
    target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true, ...init }))

  afterEach(() => wrapper.unmount())

  describe('keys', () => {
    it('moves the focus with the arrow keys and stops at both ends', () => {
      mountList()
      const [a, b, c] = links()
      b.focus()

      key(b, 'ArrowDown')
      expect(document.activeElement).toBe(c)
      key(c, 'ArrowDown')
      expect(document.activeElement).toBe(c)
      key(c, 'ArrowUp')
      key(b, 'ArrowUp')
      expect(document.activeElement).toBe(a)
    })

    it('opens the entry with Enter', () => {
      mountList()
      const click = vi.fn()
      const [a] = links()
      a.addEventListener('click', click)

      key(a, 'Enter')

      expect(click).toHaveBeenCalledOnce()
    })

    it('leaves a key with a modifier and a key outside of a link alone', () => {
      mountList()
      const [a, b] = links()
      b.focus()

      key(b, 'ArrowUp', { ctrlKey: true })
      expect(document.activeElement).toBe(b)
      key(wrapper.element, 'ArrowUp')
      expect(document.activeElement).toBe(b)
      expect(key(a, 'a')).toBe(true)
    })
  })

  describe('focus', () => {
    it('goes to the stop of the Tab key, or to the first entry without one', () => {
      mountList()
      focus.focus()
      expect(document.activeElement).toBe(links()[1])

      links().forEach(l => l.setAttribute('tabindex', '-1'))
      focus.focus()
      expect(document.activeElement).toBe(links()[0])
    })

    it('is given back to the entry that had it when the list is mounted again', () => {
      mountList({ focused: 'c' })

      expect(document.activeElement).toBe(links()[2])
    })

    it('is forgotten when it moves to something else, but not when the list is left without a target', () => {
      mountList()
      const outside = document.createElement('button')
      document.body.appendChild(outside)
      focused.value = 'a'

      links()[0].dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }))
      expect(focused.value).toBe('a')
      links()[0].dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: links()[1] }))
      expect(focused.value).toBe('a')
      links()[0].dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: outside }))
      expect(focused.value).toBeUndefined()
      outside.remove()
    })
  })

  describe('scroll position', () => {
    it('is written to the frame', () => {
      mountList()
      const area = wrapper.element as HTMLElement

      area.scrollTop = 120
      area.dispatchEvent(new Event('scroll'))

      expect(scrollTop.value).toBe(120)
    })

    it('is restored when the list is mounted again', () => {
      const top = vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set')

      mountList({ scrollTop: 80, current: 'c' })

      expect(top).toHaveBeenCalledWith(80)
      top.mockRestore()
    })

    describe('of the entry that the right side shows', () => {
      const place = (area: [number, number], items: Record<string, [number, number]>) => {
        wrapper.element.getBoundingClientRect = () => ({ top: area[0], bottom: area[1] }) as DOMRect
        links().forEach((link, i) => {
          const [top, bottom] = items['abc'[i]] ?? [0, 0]
          link.getBoundingClientRect = () => ({ top, bottom }) as DOMRect
        })
      }

      it('is shown if it is out of view when the list opens', async () => {
        mountList({ current: 'c' })
        place([100, 300], { c: [400, 430] })

        focus.revealCurrent()

        expect((wrapper.element as HTMLElement).scrollTop).toBe(215)
      })

      it('is left alone if it is in view', () => {
        mountList({ current: 'b' })
        place([100, 300], { b: [150, 180] })

        focus.revealCurrent()

        expect((wrapper.element as HTMLElement).scrollTop).toBe(0)
      })

      it('is shown when another entry becomes the current one', async () => {
        mountList({ scrollTop: 0 })
        place([100, 300], { c: [400, 430] })

        current.value = 'c'
        await nextTick()
        await nextTick()

        expect((wrapper.element as HTMLElement).scrollTop).toBe(215)
      })
    })
  })
})
