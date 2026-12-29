import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { customRef, defineComponent, h, nextTick, ref, useTemplateRef } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useKeptScroll, type ReadingPlace } from './use-kept-scroll'

// jsdom has no layout. The list is laid out from the heights of its entries: each one starts where the ones before it end, the
// container shows a window of `viewport` pixels from `scrollTop` on. A container that is `hidden` has no height and no scroll position,
// like an element with display: none.
let heights: Record<string, number>
let scrollTop: number
let hidden: boolean
const viewport = 200

function top(el: Element): number {
    if (!(el instanceof HTMLElement) || !el.dataset.scrollKey) {
        return 0
    }
    const own = [...el.parentElement!.children].slice(0, [...el.parentElement!.children].indexOf(el))
    return own.reduce((sum, e) => sum + heights[(e as HTMLElement).dataset.scrollKey!], 0) - scrollTop
}

let observed: (() => void) | undefined
let observedElements: Element[]

const keys = ref<string[]>([])
// the heights that the next render brings: an entry gets higher when the DOM is patched, not before
let heightsAfterRender: Record<string, number> | undefined
const saved = ref<ReadingPlace>({ top: 0 })
const mounted: VueWrapper[] = []

function mountList(place = saved) {
    const list = defineComponent({
        setup() {
            const container = useTemplateRef<HTMLElement>('container')
            const { onScroll } = useKeptScroll(container, place)
            return () => {
                Object.assign(heights, heightsAfterRender)
                heightsAfterRender = undefined
                return h('div', { ref: 'container', onScroll }, keys.value.map(k => h('div', { key: k, 'data-scroll-key': k }, k)))
            }
        },
    })
    const wrapper = mount(list, { attachTo: document.body })
    mounted.push(wrapper)
    return wrapper
}

const container = (wrapper: VueWrapper) => wrapper.element as HTMLElement

// the user scrolls
function scrollTo(wrapper: VueWrapper, value: number) {
    scrollTop = value
    container(wrapper).dispatchEvent(new Event('scroll'))
}

// the window is shown or hidden: the observer of the size tells it
function show(visible: boolean) {
    hidden = !visible
    scrollTop = visible ? 0 : scrollTop
    observed?.()
}

beforeEach(() => {
    heightsAfterRender = undefined
    heights = { a: 100, b: 100, c: 100, d: 100, e: 100, new: 50 }
    scrollTop = 0
    hidden = false
    keys.value = ['a', 'b', 'c', 'd', 'e']
    saved.value = { top: 0 }
    observed = undefined
    observedElements = []
    vi.stubGlobal('ResizeObserver', class {
        constructor(callback: () => void) { observed = callback }
        observe(el: Element) { observedElements.push(el) }
        disconnect() { observed = undefined }
    })
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
        const key = (this as HTMLElement).dataset?.scrollKey
        return { top: top(this), height: key ? heights[key] : viewport, bottom: 0, left: 0, right: 0, width: 0, x: 0, y: 0, toJSON: () => ({}) }
    })
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(() => hidden ? 0 : viewport)
    vi.spyOn(HTMLElement.prototype, 'scrollTop', 'get').mockImplementation(() => hidden ? 0 : scrollTop)
    vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set').mockImplementation((value: number) => { scrollTop = value })
})

afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
})

describe('keeping the scroll position of a list that grows at the top', () => {
    it('stays at the top when an entry arrives there', async () => {
        mountList()

        keys.value = ['new', ...keys.value]
        await nextTick()

        expect(scrollTop).toBe(0)
    })

    it('moves by the height of the entries that arrive above what is read', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        keys.value = ['new', ...keys.value]
        await nextTick()

        expect(scrollTop).toBe(200)
    })

    // A v-model only has its new value once the parent has rendered. The user has scrolled and the browser hasn't told it yet when an
    // entry arrives: the update itself has to notice, and must not go back to the place before.
    it('keeps what the user has just scrolled to when the saved place follows later', async () => {
        const model = customRef<ReadingPlace>(() => {
            let value: ReadingPlace = { top: 0 }
            return { get: () => value, set: (v) => { setTimeout(() => { value = v }) } }
        })
        const wrapper = mountList(model)
        scrollTo(wrapper, 150)
        await new Promise(resolve => setTimeout(resolve))
        scrollTop = 250

        keys.value = ['new', ...keys.value]
        await nextTick()

        expect(scrollTop).toBe(300)
    })

    it('moves by the height of every entry of one update', async () => {
        const wrapper = mountList()
        heights.n1 = 30
        heights.n2 = 40
        scrollTo(wrapper, 150)

        keys.value = ['n1', 'n2', ...keys.value]
        await nextTick()

        expect(scrollTop).toBe(220)
    })

    it('moves when an entry above the view changes its height', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        heightsAfterRender = { a: 130 }
        keys.value = [...keys.value]
        await nextTick()

        expect(scrollTop).toBe(180)
    })

    it('does not move when an entry below the view changes', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        heightsAfterRender = { e: 300 }
        keys.value = [...keys.value]
        await nextTick()

        expect(scrollTop).toBe(150)
    })

    it('does not move when an entry is added below', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        keys.value = [...keys.value, 'new']
        await nextTick()

        expect(scrollTop).toBe(150)
    })

    it('leaves the position alone when the entry that was read is gone', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        keys.value = []
        await nextTick()

        expect(scrollTop).toBe(150)
    })
})

describe('the position that is kept for the next time', () => {
    it('is the one the user scrolled to', () => {
        const wrapper = mountList()

        scrollTo(wrapper, 150)

        expect(saved.value.top).toBe(150)
    })

    it('follows the entries that arrive', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        keys.value = ['new', ...keys.value]
        await nextTick()

        expect(saved.value.top).toBe(200)
    })

    it('is not replaced when nothing changed, whoever shows it would update the list again', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        const kept = saved.value

        keys.value = [...keys.value]
        await nextTick()
        scrollTo(wrapper, 150)

        expect(saved.value).toBe(kept)
    })

    it('is where the list starts when it is shown again', () => {
        saved.value = { top: 120 }

        mountList()

        expect(scrollTop).toBe(120)
    })

    it('is not overwritten by the zero of a hidden list', () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        hidden = true
        container(wrapper).dispatchEvent(new Event('scroll'))

        expect(saved.value.top).toBe(150)
    })
})

describe('a list that is hidden and shown again', () => {
    it('is back where it was', () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        show(false)
        show(true)

        expect(scrollTop).toBe(150)
        expect(saved.value.top).toBe(150)
    })

    it('keeps what was read in place when entries arrived while it was hidden', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        show(false)

        keys.value = ['new', ...keys.value]
        await nextTick()
        expect(saved.value.top).toBe(150)
        show(true)

        expect(scrollTop).toBe(200)
    })

    // The browser shows the list with its old position and tells the size afterwards. What happens in between must not take that
    // position for the one the user chose.
    it('ignores a scroll event of the browser before the size is told', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        show(false)
        keys.value = ['new', ...keys.value]
        await nextTick()

        hidden = false
        scrollTo(wrapper, 150)
        observed!()

        expect(scrollTop).toBe(200)
    })

    it('counts an entry that arrives before the size is told', async () => {
        const wrapper = mountList()
        heights.later = 30
        scrollTo(wrapper, 150)
        show(false)
        keys.value = ['new', ...keys.value]
        await nextTick()

        hidden = false
        keys.value = ['later', ...keys.value]
        await nextTick()
        observed!()

        expect(scrollTop).toBe(230)
    })

    it('is restored when it was hidden from the start', () => {
        hidden = true
        saved.value = { top: 120 }
        mountList()
        expect(scrollTop).toBe(0)

        show(true)

        expect(scrollTop).toBe(120)
    })

    it('does not move while it is hidden', async () => {
        mountList()
        hidden = true

        keys.value = ['new', ...keys.value]
        await nextTick()

        expect(scrollTop).toBe(0)
    })
})

// The list is built again when the user leaves the output and comes back. Entries that arrived in between (an answer that was on
// its way) are above what was read: the new list starts at the entry, not at the pixels.
describe('a list that is built again', () => {
    it('shows what was read where it was when an entry arrived in between', () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        wrapper.unmount()

        keys.value = ['new', ...keys.value]
        scrollTop = 0
        mountList()

        expect(scrollTop).toBe(200)
    })

    it('stays at the top when an entry arrived in between', () => {
        const wrapper = mountList()
        wrapper.unmount()

        keys.value = ['new', ...keys.value]
        mountList()

        expect(scrollTop).toBe(0)
    })

    it('falls back to the pixels when the entry that was read is gone', () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        wrapper.unmount()

        keys.value = ['a', 'c', 'd', 'e']
        scrollTop = 0
        mountList()

        expect(scrollTop).toBe(150)
    })

    it('shows what was read where it was when the list was hidden at the moment it was left', () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)
        show(false)
        wrapper.unmount()

        keys.value = ['new', ...keys.value]
        hidden = false
        scrollTop = 0
        mountList()

        expect(scrollTop).toBe(200)
    })

    it('does not keep the entry of a list that was cleared', async () => {
        const wrapper = mountList()
        scrollTo(wrapper, 150)

        keys.value = []
        await nextTick()
        // the browser cuts the position of the empty list and tells it
        scrollTo(wrapper, 0)
        wrapper.unmount()
        keys.value = ['new', ...keys.value]
        mountList()

        expect(scrollTop).toBe(0)
    })
})

describe('observing the size', () => {
    it('watches the container and stops with the list', () => {
        const wrapper = mountList()
        expect(observedElements).toEqual([container(wrapper)])

        wrapper.unmount()

        expect(observed).toBeUndefined()
    })
})
