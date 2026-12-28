import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'

let SplitPane: typeof import('./SplitPane.vue').default
const mounted: VueWrapper[] = []

function mountPane(props: { single?: boolean, outputCount?: number, outputErrors?: number, pane?: 'script' | 'output' } = {}) {
    const wrapper = mount(SplitPane, {
        props: { single: false, outputCount: 0, outputErrors: 0, ...props },
        slots: { script: '<div id="script">script</div>', output: '<div id="output">output</div>' },
    })
    mounted.push(wrapper)
    return wrapper
}

const border = (view: VueWrapper) => view.get('[role="separator"]')
const hasBorder = (view: VueWrapper) => view.find('[role="separator"]').exists()
const visible = (view: VueWrapper, id: string) => (view.get(id).element.closest('.split-pane-side') as HTMLElement).style.display !== 'none'
const switchButton = (view: VueWrapper, name: string) => view.findAll('[role="group"] button').find(b => b.text().startsWith(name))!

describe('SplitPane', () => {
    beforeEach(async () => {
        localStorage.clear()
        vi.resetModules()
        SplitPane = (await import('./SplitPane.vue')).default
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
    })

    describe('with room for both sides', () => {
        it('shows script and output with a border between them and no switch', () => {
            const view = mountPane()

            expect(visible(view, '#script')).toBe(true)
            expect(visible(view, '#output')).toBe(true)
            expect(view.find('[role="group"]').exists()).toBe(false)
            expect(hasBorder(view)).toBe(true)
        })

        it('names the border, tells its place and its limits and takes the focus', () => {
            const view = mountPane()

            expect(border(view).attributes()).toMatchObject({
                'aria-label': 'Width of the output',
                'aria-orientation': 'vertical',
                'aria-valuenow': '42',
                'aria-valuemin': '25',
                'aria-valuemax': '70',
                tabindex: '0',
            })
        })

        it('gives the output its share of the width', () => {
            const view = mountPane()

            expect(view.get('.split-pane-output').attributes('style')).toContain('flex-basis: 42%')
        })

        it('moves the border with the arrow keys and tells the new place', async () => {
            const view = mountPane()

            await border(view).trigger('keydown', { key: 'ArrowLeft' })
            expect(border(view).attributes('aria-valuenow')).toBe('45')
            expect(view.get('.split-pane-output').attributes('style')).toContain('flex-basis: 45%')

            await border(view).trigger('keydown', { key: 'ArrowRight' })
            await border(view).trigger('keydown', { key: 'ArrowRight' })
            expect(border(view).attributes('aria-valuenow')).toBe('39')
        })

        it('follows the pointer while it is held on the border, and not before', async () => {
            const view = mountPane()
            const sides = view.get('.split-pane-sides').element
            // the sides are 1000 px wide and start at 100 px
            sides.getBoundingClientRect = () => ({ left: 100, width: 1000 }) as DOMRect
            const element = border(view).element
            const held = new Set<number>()
            element.setPointerCapture = (id: number) => { held.add(id) }
            element.hasPointerCapture = (id: number) => held.has(id)
            const pointer = (type: string, clientX: number) => {
                const event = new MouseEvent(type, { clientX, bubbles: true })
                Object.defineProperty(event, 'pointerId', { value: 1 })
                element.dispatchEvent(event)
            }

            pointer('pointermove', 700)
            expect(border(view).attributes('aria-valuenow')).toBe('42')

            pointer('pointerdown', 700)
            pointer('pointermove', 600)
            await view.vm.$nextTick()
            expect(border(view).attributes('aria-valuenow')).toBe('50')
        })

        it('does not take other keys', async () => {
            const view = mountPane()
            const event = new KeyboardEvent('keydown', { key: 'Tab', cancelable: true })

            border(view).element.dispatchEvent(event)

            expect(event.defaultPrevented).toBe(false)
            expect(border(view).attributes('aria-valuenow')).toBe('42')
        })

        it('keeps the place of an earlier visit', async () => {
            localStorage.setItem('playground-split', '60')
            vi.resetModules()
            SplitPane = (await import('./SplitPane.vue')).default

            expect(border(mountPane()).attributes('aria-valuenow')).toBe('60')
        })
    })

    describe('with room for one side', () => {
        it('shows the script first, and no border', () => {
            const view = mountPane({ single: true })

            expect(visible(view, '#script')).toBe(true)
            expect(visible(view, '#output')).toBe(false)
            expect(hasBorder(view)).toBe(false)
        })

        it('offers a group named Show, the button of the shown side is pressed', () => {
            const view = mountPane({ single: true })

            expect(view.get('[role="group"]').attributes('aria-label')).toBe('Show')
            expect(switchButton(view, 'Script').attributes('aria-pressed')).toBe('true')
            expect(switchButton(view, 'Output').attributes('aria-pressed')).toBe('false')
        })

        it('switches to the output and back, both stay in the page', async () => {
            const view = mountPane({ single: true })

            await switchButton(view, 'Output').trigger('click')
            expect(visible(view, '#script')).toBe(false)
            expect(visible(view, '#output')).toBe(true)
            expect(switchButton(view, 'Output').attributes('aria-pressed')).toBe('true')

            await switchButton(view, 'Script').trigger('click')
            expect(visible(view, '#script')).toBe(true)
            expect(view.find('#output').exists()).toBe(true)
        })

        it('follows the pane that the owner asks for', async () => {
            const view = mountPane({ single: true, pane: 'output' })
            expect(visible(view, '#output')).toBe(true)

            await view.setProps({ pane: 'script' })
            expect(visible(view, '#script')).toBe(true)
        })

        it('tells what the output holds beside its name, and the errors next to the switch', () => {
            const view = mountPane({ single: true, outputCount: 5, outputErrors: 2 })

            expect(switchButton(view, 'Output').text()).toBe('Output 5')
            expect(view.get('.split-pane-errors').text()).toBe('2 errors')
        })

        it('says nothing about an empty output', () => {
            const view = mountPane({ single: true, outputCount: 0, outputErrors: 0 })

            expect(switchButton(view, 'Output').text()).toBe('Output')
            expect(view.find('.split-pane-errors').exists()).toBe(false)
        })

        it('says error for a single one', () => {
            expect(mountPane({ single: true, outputErrors: 1 }).get('.split-pane-errors').text()).toBe('1 error')
        })
    })
})
