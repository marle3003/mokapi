import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useCoveredDetail, useCoveredList, useCoveredResults, useCoveringPanel } from '@/composables/use-covering-panel'
import { panelSlotId } from '@/composables/panel-slot'

// A log in the dashboard view, its panel in the place beside the view. `narrow` stands for the width
// rule of the stylesheet, which hides the whole view behind the panel (a hidden element loses its
// scroll position, so does the view here).
function mountLog(options: { narrow: boolean, alone?: boolean }) {
    const selected = ref<string>()
    const body = document.createElement('div')
    const view = document.createElement('div')
    // a log mounted alone has neither the view nor the place of the layout
    view.className = options.alone ? '' : 'dashboard-view'
    const slot = document.createElement('div')
    slot.id = panelSlotId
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
    const wrapper = mount(Log, { attachTo: view })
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

// The frame of a service: the log that owns the selection on the left, the entry with its own log on the right,
// the panel in its place beside the entry. The stylesheet hides the entry (a hidden element loses its scroll
// position) while the panel is there.
function mountFrame() {
    const selected = ref<string>()
    const frame = document.createElement('div')
    frame.className = 'two-sides'
    document.body.append(frame)
    let scrollTop = 0
    const Frame = defineComponent({
        setup() {
            const root = useTemplateRef<HTMLElement>('root')
            useCoveredDetail(root, selected)
            watch(selected, () => {
                const area = frame.querySelector<HTMLElement>('.detail-scroll')!
                area.style.display = selected.value ? 'none' : ''
                if (selected.value) {
                    scrollTop = 0
                }
            }, { flush: 'post' })
            return { selected }
        },
        template: `
            <div ref="root">
                <section class="sides-left"><p data-event-id="a"><a href="/left/a">left a</a></p></section>
                <section class="detail-side">
                    <div class="detail-scroll">
                        <p data-event-id="a"><a href="/right/a">right a</a></p>
                        <p data-event-id="b"><button type="button">right b</button></p>
                    </div>
                    <div class="detail-panel-place"><section v-if="selected" class="log-detail-panel"><button class="log-detail-back">/pet</button></section></div>
                </section>
            </div>`,
    })
    const wrapper = mount(Frame, { attachTo: frame })
    const area = frame.querySelector<HTMLElement>('.detail-scroll')!
    Object.defineProperty(area, 'scrollTop', { get: () => scrollTop, set: (value: number) => { scrollTop = value } })
    const select = async (id: string | undefined) => {
        selected.value = id
        await nextTick()
        await nextTick()
    }
    const link = (selector: string) => frame.querySelector<HTMLElement>(selector)!
    return { wrapper, frame, area, select, link }
}

describe('useCoveredDetail', () => {
    let mounted: ReturnType<typeof mountFrame> | undefined
    afterEach(() => {
        mounted?.wrapper.unmount()
        mounted?.frame.remove()
    })

    it('restores the scroll position of the entry and focuses the row of the last selected request that was clicked in it', async () => {
        const { area, select, link } = mounted = mountFrame()
        area.scrollTop = 120
        link('.detail-scroll [data-event-id="a"] a').focus()

        await select('a')
        expect(area.scrollTop).toBe(0)
        // the focused row is hidden with the entry, the focus goes to the button back of the panel
        expect(document.activeElement?.textContent).toBe('/pet')
        await select('b')
        await select(undefined)

        expect(area.scrollTop).toBe(120)
        expect(document.activeElement).toBe(link('.detail-scroll [data-event-id="b"] button'))
    })

    it('leaves the focus on the row of the log on the left, from which the request was opened', async () => {
        const { select, link } = mounted = mountFrame()
        link('.sides-left a').focus()

        await select('a')
        expect(document.activeElement).toBe(link('.sides-left a'))
        await select(undefined)

        expect(document.activeElement).toBe(link('.sides-left a'))
    })

    it('does not focus a row that the entry does not have', async () => {
        const { select } = mounted = mountFrame()

        await select('x')
        await select(undefined)

        expect(document.activeElement).toBe(document.body)
    })

    it('leaves scroll position and focus alone where the entry is not covered', async () => {
        const { area, select } = mounted = mountFrame()
        area.scrollTop = 120
        await select('a')
        area.style.display = ''
        area.scrollTop = 150

        await select(undefined)

        expect(area.scrollTop).toBe(150)
    })
})

// The Timeline: the list side on the left owns the selection, the chain with its embedded panel on the right. The
// rows carry the id of the root of the chain, the selection can be an effect. Below 760 px the list side is hidden
// (display: none on the parent of the scroll area), which resets its scroll position.
function mountTimeline() {
    const selected = ref<string>()
    const frame = document.createElement('div')
    document.body.append(frame)
    let scrollTop = 0
    const Timeline = defineComponent({
        setup() {
            const sides = useTemplateRef<HTMLElement>('sides')
            const rootOf: Record<string, string> = { root: 'root', effect: 'root', other: 'other' }
            useCoveredList(sides, selected, id => rootOf[id])
            watch(selected, () => {
                sides.value!.querySelector<HTMLElement>('.sides-left')!.style.display = selected.value ? 'none' : ''
                if (selected.value) {
                    scrollTop = 0
                }
            }, { flush: 'post' })
            return { selected }
        },
        template: `
            <div ref="sides">
                <section class="sides-left">
                    <div class="log-layout">
                        <p data-event-id="root"><a href="/events/root">root</a></p>
                        <p data-event-id="other"><button type="button">other</button></p>
                    </div>
                </section>
                <section class="detail-side">
                    <button class="detail-back">Timeline</button>
                    <!-- the chain has its panel whenever it is open -->
                    <section v-if="selected" class="log-detail-panel"></section>
                </section>
            </div>`,
    })
    const wrapper = mount(Timeline, { attachTo: frame })
    const area = frame.querySelector<HTMLElement>('.log-layout')!
    Object.defineProperty(area, 'scrollTop', { get: () => scrollTop, set: (value: number) => { scrollTop = value } })
    const select = async (id: string | undefined) => {
        selected.value = id
        await nextTick()
        await nextTick()
    }
    return { wrapper, frame, area, select, row: (id: string) => frame.querySelector<HTMLElement>(`[data-event-id="${id}"] :is(a, button)`)! }
}

describe('useCoveredList', () => {
    let mounted: ReturnType<typeof mountTimeline> | undefined
    afterEach(() => {
        mounted?.wrapper.unmount()
        mounted?.frame.remove()
    })

    it('focuses the button back of the chain when a click in the list hides the list', async () => {
        const { row, select } = mounted = mountTimeline()
        row('root').focus()

        await select('root')

        expect(document.activeElement?.textContent).toBe('Timeline')
    })

    it('leaves the focus alone for a direct link, nothing in the list had it', async () => {
        const { select } = mounted = mountTimeline()

        await select('effect')

        expect(document.activeElement).toBe(document.body)
    })

    it('restores the scroll position and focuses the row of the chain of a selected effect, although its embedded panel is still in the document', async () => {
        const { area, row, select } = mounted = mountTimeline()
        area.scrollTop = 120
        row('root').focus()
        await select('root')
        expect(area.scrollTop).toBe(0)
        await select('effect')

        document.querySelector<HTMLElement>('.detail-back')!.blur()
        await select(undefined)

        expect(area.scrollTop).toBe(120)
        expect(document.activeElement).toBe(row('root'))
    })

    it('has no row for a selection that the list does not have', async () => {
        const { row, select } = mounted = mountTimeline()
        row('root').focus()
        await select('root')
        document.querySelector<HTMLElement>('.detail-back')!.blur()

        await select('gone')
        await select(undefined)

        expect(document.activeElement).toBe(document.body)
    })

    it('leaves scroll position and focus alone where the list is beside the chain', async () => {
        const { area, select, frame } = mounted = mountTimeline()
        area.scrollTop = 120
        const list = frame.querySelector<HTMLElement>('.sides-left')!
        await select('root')
        list.style.display = ''
        area.scrollTop = 150

        await select(undefined)

        expect(area.scrollTop).toBe(150)
    })
})


// The search: the list on the left owns the selection, the result on the right replaces it below 760 px, where the stylesheet hides
// the whole list side. A row carries the key of its result (`data-search-key`), the scroll area is `.search-scroll`.
function mountSearch() {
    const selected = ref<string>()
    const frame = document.createElement('div')
    document.body.append(frame)
    let scrollTop = 0

    const Search = defineComponent({
        setup() {
            const sides = useTemplateRef<HTMLElement>('sides')
            useCoveredResults(sides, selected)
            watch(selected, () => {
                sides.value!.querySelector<HTMLElement>('.sides-left')!.style.display = selected.value ? 'none' : ''
                if (selected.value) {
                    scrollTop = 0
                }
            }, { flush: 'post' })
            return { selected }
        },
        template: `
            <div ref="sides">
                <section class="sides-left">
                    <div class="search-scroll">
                        <ul>
                            <li data-search-key="event:http:a"><a href="/search?selected=a">a</a></li>
                            <li data-search-key="kafka:Orders:topic"><a href="/search?selected=b">b</a></li>
                        </ul>
                    </div>
                </section>
                <section class="detail-side"><button class="detail-back">Results</button></section>
            </div>`,
    })
    const wrapper = mount(Search, { attachTo: frame })
    const area = frame.querySelector<HTMLElement>('.search-scroll')!
    Object.defineProperty(area, 'scrollTop', { get: () => scrollTop, set: (value: number) => { scrollTop = value } })
    const select = async (key: string | undefined) => {
        selected.value = key
        await nextTick()
        await nextTick()
    }
    return { wrapper, frame, area, select, row: (key: string) => frame.querySelector<HTMLElement>(`[data-search-key="${key}"] a`)! }
}

describe('useCoveredResults', () => {
    let mounted: ReturnType<typeof mountSearch> | undefined
    afterEach(() => {
        mounted?.wrapper.unmount()
        mounted?.frame.remove()
    })

    it('focuses the button back when a click in the list hides the list', async () => {
        const { row, select } = mounted = mountSearch()
        row('event:http:a').focus()

        await select('event:http:a')

        expect(document.activeElement?.textContent).toBe('Results')
    })

    it('restores the scroll position and focuses the row of the result that was open, whatever its key looks like', async () => {
        const { area, row, select } = mounted = mountSearch()
        area.scrollTop = 120
        row('kafka:Orders:topic').focus()
        await select('kafka:Orders:topic')
        expect(area.scrollTop).toBe(0)

        document.querySelector<HTMLElement>('.detail-back')!.blur()
        await select(undefined)

        expect(area.scrollTop).toBe(120)
        expect(document.activeElement).toBe(row('kafka:Orders:topic'))
    })

    it('leaves the focus alone for a link to a result, nothing in the list had it', async () => {
        const { select } = mounted = mountSearch()

        await select('event:http:a')

        expect(document.activeElement).toBe(document.body)
    })
})
