import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useCoveringPanel } from '@/composables/use-covering-panel'
import { panelSlotId, panelSlotKey } from '@/composables/panel-slot'

// A log in the dashboard view, its panel in the place beside the view. `narrow` stands for the width
// rule of the stylesheet, which hides the whole view behind the panel (a hidden element loses its
// scroll position, so does the view here).
//
// `detail` puts the log in the right side of a service instead: its own scroll area and its own place for the
// panel, which the frame of the service provides.
function mountLog(options: { narrow: boolean, alone?: boolean, detail?: boolean }) {
    const selected = ref<string>()
    const body = document.createElement('div')
    const view = document.createElement('div')
    // a log mounted alone has neither the view nor the place of the layout
    view.className = options.alone ? '' : options.detail ? 'detail-scroll' : 'dashboard-view'
    const slot = document.createElement('div')
    slot.id = options.detail ? 'detail-panel-slot' : panelSlotId
    body.append(view, slot)
    document.body.append(body)
    let scrollTop = 0
    Object.defineProperty(view, 'scrollTop', { get: () => scrollTop, set: (value: number) => { scrollTop = value } })

    const Log = defineComponent({
        setup() {
            const log = useTemplateRef<HTMLElement>('log')
            useCoveringPanel(log, selected)
            watch(selected, () => {
                const covered = !!selected.value && options.narrow
                view.style.display = covered ? 'none' : ''
                if (covered) {
                    scrollTop = 0
                }
            }, { flush: 'post' })
            return { selected, to: `#${slot.id}`, alone: options.alone }
        },
        template: `
            <div ref="log">
                <section class="log-list">
                    <p data-event-id="a"><a href="/mails/1">a</a></p>
                    <p data-event-id="b"><button type="button">b</button></p>
                </section>
            </div>
            <Teleport :to="to" :disabled="alone">
                <section v-if="selected" class="log-detail-panel"><button class="log-detail-back">Requests</button></section>
            </Teleport>`,
    })
    const global = options.detail ? { provide: { [panelSlotKey as symbol]: `#${slot.id}` } } : {}
    const wrapper = mount(Log, { attachTo: view, global })
    const select = async (id: string | undefined) => {
        selected.value = id
        await nextTick()
        await nextTick()
    }
    // the link or button that opens the panel for the row
    const link = (id: string) => view.querySelector(`[data-event-id="${id}"] :is(a, button)`)
    return { wrapper, view, body, select, link }
}

describe('useCoveringPanel', () => {
    let mounted: ReturnType<typeof mountLog> | undefined
    afterEach(() => {
        mounted?.wrapper.unmount()
        mounted?.body.remove()
    })

    it('focuses the button back to the log in the panel that covers the view', async () => {
        const { select } = mounted = mountLog({ narrow: true })

        await select('a')

        expect(document.activeElement?.textContent).toBe('Requests')
    })

    it('restores the scroll position of the view and focuses the last selected row when the panel closes', async () => {
        const { view, select, link } = mounted = mountLog({ narrow: true })
        view.scrollTop = 120
        await select('a')
        expect(view.scrollTop).toBe(0)
        await select('b')

        await select(undefined)

        expect(view.scrollTop).toBe(120)
        expect(document.activeElement).toBe(link('b'))
    })

    it('does not take a panel for covering where only the list is hidden', async () => {
        const { view, select } = mounted = mountLog({ narrow: false })
        view.scrollTop = 120
        await select('a')
        view.querySelector<HTMLElement>('.log-list')!.style.display = 'none'
        view.scrollTop = 150

        await select(undefined)

        expect(view.scrollTop).toBe(150)
    })

    it('works with the scroll area and the place of the right side of a service', async () => {
        const { view, select, link } = mounted = mountLog({ narrow: true, detail: true })
        view.scrollTop = 80

        await select('a')
        expect(document.activeElement?.textContent).toBe('Requests')
        await select(undefined)

        expect(view.scrollTop).toBe(80)
        expect(document.activeElement).toBe(link('a'))
    })

    it('a log mounted alone opens and closes its panel without an error', async () => {
        const { body, select } = mounted = mountLog({ narrow: true, alone: true })

        await select('a')
        expect(body.querySelector('.log-detail-panel')).not.toBeNull()
        await select(undefined)

        expect(body.querySelector('.log-detail-panel')).toBeNull()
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

    it('focuses the row after a close without a scrolled view', async () => {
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

        expect(first.body.contains(document.activeElement)).toBe(true)
        second.wrapper.unmount()
        second.body.remove()
    })
})
