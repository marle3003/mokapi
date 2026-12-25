import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, useTemplateRef } from 'vue'
import { useCoveringWidth } from '@/composables/covering-width'

let resize: () => void
const disconnect = vi.fn()

class FakeResizeObserver {
    constructor(callback: () => void) { resize = callback }
    observe = vi.fn()
    disconnect = disconnect
}

// the dashboard body with a view that has 2rem of padding on both sides (64 px), as wide as `width`
let width = 0
function mountBody() {
    return mount(defineComponent({
        setup() {
            const body = useTemplateRef<HTMLElement>('body')
            return { covers: useCoveringWidth(body) }
        },
        template: '<div ref="body"><div class="dashboard-view" style="padding: 0 32px"></div></div>',
    }), { attachTo: document.body })
}
const covers = (wrapper: ReturnType<typeof mountBody>) => (wrapper.vm as unknown as { covers: boolean }).covers

describe('useCoveringWidth', () => {
    beforeEach(() => {
        vi.stubGlobal('ResizeObserver', FakeResizeObserver)
        vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => width)
    })
    afterEach(() => {
        vi.restoreAllMocks()
        vi.unstubAllGlobals()
        disconnect.mockClear()
        document.body.innerHTML = ''
    })

    it.each([[923, true], [924, false]])('measures at once: a body of %i px covers: %s', (value, expected) => {
        width = value

        expect(covers(mountBody())).toBe(expected)
    })

    it('needs 860 px for list and panel, beside the padding of the view, and follows the width', async () => {
        width = 1000
        const wrapper = mountBody()
        expect(covers(wrapper)).toBe(false)

        width = 923
        resize()
        await nextTick()
        expect(covers(wrapper)).toBe(true)

        width = 924
        resize()
        await nextTick()
        expect(covers(wrapper)).toBe(false)
    })

    it('does not cover a body without a view', () => {
        width = 100
        const wrapper = mount(defineComponent({
            setup() {
                const body = useTemplateRef<HTMLElement>('body')
                return { covers: useCoveringWidth(body) }
            },
            template: '<div ref="body"></div>',
        }))

        expect((wrapper.vm as unknown as { covers: boolean }).covers).toBe(false)
    })

    it('stops watching when the body goes', () => {
        width = 1000
        const wrapper = mountBody()

        wrapper.unmount()

        expect(disconnect).toHaveBeenCalled()
    })
})
