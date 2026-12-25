import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, nextTick, ref, useTemplateRef } from 'vue'
import { useCoveringPanel } from '@/composables/use-covering-panel'

// A log in the scroll area of the dashboard. `narrow` stands for the container query of the
// stylesheet, which hides the list behind the panel.
function mountLog(options: { narrow: boolean, outsideView?: boolean }) {
    const selected = ref<string>()
    const Log = defineComponent({
        setup() {
            const log = useTemplateRef<HTMLElement>('log')
            useCoveringPanel(log, selected)
            return { selected, narrow: options.narrow }
        },
        template: `
            <div ref="log">
                <div class="log-layout">
                    <section class="log-list" :style="{ display: selected && narrow ? 'none' : 'block' }">
                        <p data-event-id="a"><a href="/mails/1">a</a></p>
                        <p data-event-id="b"><button type="button">b</button></p>
                    </section>
                    <section v-if="selected" class="log-detail-panel"><button class="log-detail-back">Requests</button></section>
                </div>
            </div>`,
    })
    const view = document.createElement('div')
    // component tests and other pages can mount a log without the scroll area of the dashboard
    view.className = options.outsideView ? '' : 'dashboard-view'
    let scrollTop = 0
    Object.defineProperty(view, 'scrollTop', { get: () => scrollTop, set: (value: number) => { scrollTop = value } })
    document.body.append(view)
    const wrapper = mount(Log, { attachTo: view })
    const select = async (id: string | undefined) => {
        selected.value = id
        await nextTick()
        await nextTick()
    }
    // the link or button that opens the panel for the row
    const link = (id: string) => wrapper.element.querySelector(`[data-event-id="${id}"] :is(a, button)`)
    return { wrapper, view, select, link }
}

describe('useCoveringPanel', () => {
    let mounted: ReturnType<typeof mountLog> | undefined
    afterEach(() => {
        mounted?.wrapper.unmount()
        mounted?.view.remove()
    })

    it('shows the panel from its top and focuses the button back to the log', async () => {
        const { view, select } = mounted = mountLog({ narrow: true })
        view.scrollTop = 120

        await select('a')

        expect(view.scrollTop).toBe(0)
        expect(document.activeElement?.textContent).toBe('Requests')
    })

    it('restores the scroll position and focuses the last selected row when the panel closes', async () => {
        const { view, select, link } = mounted = mountLog({ narrow: true })
        view.scrollTop = 120
        await select('a')
        view.scrollTop = 40
        await select('b')
        expect(view.scrollTop).toBe(0)

        await select(undefined)

        expect(view.scrollTop).toBe(120)
        expect(document.activeElement).toBe(link('b'))
    })

    it('a log outside the dashboard view opens and closes its panel without an error', async () => {
        const { select, link } = mounted = mountLog({ narrow: true, outsideView: true })

        await select('a')
        expect(document.activeElement?.textContent).toBe('Requests')
        await select(undefined)

        expect(document.activeElement).toBe(link('a'))
    })

    it('leaves scroll position and focus alone where the panel is beside the log', async () => {
        const { view, select } = mounted = mountLog({ narrow: false })
        view.scrollTop = 120

        await select('a')
        view.scrollTop = 150
        await select(undefined)

        expect(view.scrollTop).toBe(150)
        expect(document.activeElement).toBe(document.body)
    })

    it('focuses the row after a close without a scrolled log', async () => {
        const { view, select, link } = mounted = mountLog({ narrow: true })
        await select('a')

        await select(undefined)

        expect(view.scrollTop).toBe(0)
        expect(document.activeElement).toBe(link('a'))
    })

    it('leaves the focus to the other log of the view when the selection moves there', async () => {
        const first = mounted = mountLog({ narrow: true })
        const second = mountLog({ narrow: true })
        await second.select('a')

        // one selection per view: opening the panel of the first log closes the other one
        void first.select('a')
        await second.select(undefined)

        expect(first.view.contains(document.activeElement)).toBe(true)
        second.wrapper.unmount()
        second.view.remove()
    })
})
