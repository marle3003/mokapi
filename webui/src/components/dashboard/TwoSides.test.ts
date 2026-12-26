import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import TwoSides from './TwoSides.vue'

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200
let measure: () => void

beforeEach(() => {
  room = 1200
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('dashboard-body') ? room : 0
  })
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => void) { measure = callback }
    observe() {}
    disconnect() {}
  })
})

const mounted: VueWrapper[] = []
afterEach(() => {
  mounted.splice(0).forEach(w => w.unmount())
  document.body.innerHTML = ''
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

type Props = { split?: boolean, detailWanted?: boolean, keepList?: boolean }

async function mountSides(props: Props = {}, slots: Record<string, unknown> = {}) {
  const body = document.createElement('div')
  body.className = 'dashboard-body'
  document.body.append(body)
  const wrapper = mount(TwoSides, {
    props: { split: true, detailWanted: false, listLabel: 'Chains', ...props },
    slots: Object.fromEntries(Object.entries({
      list: ({ single }: { single: boolean }) => `list ${single ? 'single' : 'both'}`,
      detail: ({ single }: { single: boolean }) => h('section', { class: 'the-detail' }, `detail ${single ? 'single' : 'both'}`),
      ...slots,
    }).filter(([, slot]) => slot !== undefined)),
    attachTo: body,
  })
  mounted.push(wrapper)
  // the room is known after the frame is mounted
  await nextTick()
  return wrapper
}

const listOf = (wrapper: VueWrapper) => wrapper.find('.sides-left')
const isHidden = (el: { element: Element }) => (el.element as HTMLElement).style.display === 'none'

describe('TwoSides', () => {
  describe('room', () => {
    it('shows both sides at 760 px', async () => {
      room = 760
      const wrapper = await mountSides()

      expect(wrapper.classes()).not.toContain('is-single')
      expect(listOf(wrapper).text()).toBe('list both')
      expect(wrapper.get('.the-detail').text()).toBe('detail both')
    })

    it('shows one side at 759 px: the list, until the detail is wanted', async () => {
      room = 759
      const wrapper = await mountSides()

      expect(wrapper.classes()).toContain('is-single')
      expect(listOf(wrapper).text()).toBe('list single')
      expect(wrapper.find('.the-detail').exists()).toBe(false)

      await wrapper.setProps({ detailWanted: true })

      expect(wrapper.get('.the-detail').text()).toBe('detail single')
      expect(listOf(wrapper).exists()).toBe(false)
    })

    it('follows the room when the window changes', async () => {
      const wrapper = await mountSides()
      expect(wrapper.classes()).not.toContain('is-single')

      room = 700
      measure()
      await nextTick()

      expect(wrapper.classes()).toContain('is-single')
    })

    it('measures before it mounts anything', async () => {
      // without a body the frame measures itself: jsdom says 0
      const wrapper = mount(TwoSides, { props: { split: true, detailWanted: false, listLabel: 'L' }, slots: { list: 'x' } })
      mounted.push(wrapper)
      await nextTick()

      expect(wrapper.classes()).toContain('is-single')
    })
  })

  describe('width of the list', () => {
    it.each([[1200, 456], [700, 320], [1600, 520]])('is 38 percent of %s px, between 320 and 520 px', async (width, expected) => {
      room = width
      const wrapper = await mountSides()

      expect((wrapper.element as HTMLElement).style.getPropertyValue('--list-width')).toBe(`${expected}px`)
    })
  })

  describe('a view without two sides', () => {
    it('shows only the list, whatever the room is, and no detail', async () => {
      room = 400
      const wrapper = await mountSides({ split: false, detailWanted: true })

      expect(wrapper.classes()).not.toContain('is-split')
      expect(listOf(wrapper).exists()).toBe(true)
      expect(isHidden(listOf(wrapper))).toBe(false)
      expect(wrapper.find('.the-detail').exists()).toBe(false)
    })
  })

  describe('list that stays mounted', () => {
    it('is hidden, not removed, while the detail covers it', async () => {
      room = 500
      const wrapper = await mountSides({ detailWanted: true, keepList: true })

      expect(listOf(wrapper).exists()).toBe(true)
      expect(isHidden(listOf(wrapper))).toBe(true)
      expect(wrapper.find('.the-detail').exists()).toBe(true)
    })

    it('is shown again when the list is wanted', async () => {
      room = 500
      const wrapper = await mountSides({ detailWanted: true, keepList: true })

      await wrapper.setProps({ detailWanted: false })

      expect(isHidden(listOf(wrapper))).toBe(false)
    })
  })

  describe('slots', () => {
    it('names the list', async () => {
      expect(listOf(await mountSides({}, {})).attributes('aria-label')).toBe('Chains')
    })

    it('shows the notice above both sides, with `single`, only if there is one', async () => {
      room = 500
      const wrapper = await mountSides({}, { notice: ({ single }: { single: boolean }) => `notice ${single ? 'single' : 'both'}` })

      expect(wrapper.get('.sides-notice').text()).toBe('notice single')
      expect((await mountSides()).find('.sides-notice').exists()).toBe(false)
    })

    it('has no body without a list and a detail', async () => {
      const wrapper = await mountSides({}, { list: undefined, detail: undefined })

      expect(wrapper.find('.sides-body').exists()).toBe(false)
    })

    it('tells a click in the list', async () => {
      const wrapper = await mountSides()

      await listOf(wrapper).trigger('click')
      await wrapper.get('.the-detail').trigger('click')

      expect(wrapper.emitted('listClick')).toHaveLength(1)
    })
  })
})
