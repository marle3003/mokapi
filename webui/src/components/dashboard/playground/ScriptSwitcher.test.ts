import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import type { ScriptSummary } from '@/composables/playground-drafts'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

const scripts: ScriptSummary[] = [
    { name: 'orders.ts', status: 'running', changed: true },
    { name: 'pricing.js', status: 'error', changed: false, reason: 'Line 2: boom' },
    { name: 'sensors.js', status: 'stopped', changed: false },
]

let api: typeof import('@/test-support/playground-dashboard-api')
let ScriptSwitcher: typeof import('./ScriptSwitcher.vue').default
const mounted: VueWrapper[] = []

async function mountSwitcher(current = 'orders.ts') {
    const { wrapper, router } = await api.mountAt(ScriptSwitcher, { current, scripts }, `/playground/${current}`)
    // the focus is only tracked in the document
    document.body.append(wrapper.element)
    mounted.push(wrapper)
    return Object.assign(wrapper, { router })
}

type View = VueWrapper
const trigger = (view: View) => view.get('button[aria-haspopup="menu"]')
const items = (view: View) => view.findAll('[role="menuitem"]')
const key = (view: View, name: string) => view.get('.script-switcher').trigger('keydown', { key: name })

describe('ScriptSwitcher', () => {
    beforeEach(async () => {
        api = await loadPlaygroundDashboard()
        ScriptSwitcher = (await import('./ScriptSwitcher.vue')).default
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
        resetDashboard()
    })

    it('shows the name of the script as the button of a closed menu', async () => {
        const view = await mountSwitcher()

        expect(trigger(view).text()).toBe('orders.ts')
        expect(trigger(view).attributes('aria-expanded')).toBe('false')
        expect(items(view)).toHaveLength(0)
    })

    it('lists all scripts with their status and the way to the start page', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')

        expect(trigger(view).attributes('aria-expanded')).toBe('true')
        expect(items(view).map(i => i.text())).toEqual([
            'orders.tschangedrunning', 'pricing.jsfailed', 'sensors.jsstopped', 'New script or template...',
        ])
        expect(items(view).map(i => i.attributes('href'))).toEqual([
            '/playground/orders.ts', '/playground/pricing.js', '/playground/sensors.js', '/playground',
        ])
        expect(items(view)[0].attributes('aria-current')).toBe('true')
        expect(items(view)[1].attributes('aria-current')).toBeUndefined()
    })

    it('gives every entry a title with the full name, the menu cuts long ones', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')

        expect(items(view).slice(0, 3).map(i => i.attributes('title'))).toEqual(['orders.ts', 'pricing.js', 'sensors.js'])
    })

    it('puts the focus on the open script when it opens', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')
        await flushPromises()

        expect(document.activeElement).toBe(items(view)[0].element)
    })

    it('puts the focus on the open script when it is not the first, so a long list shows it', async () => {
        const view = await mountSwitcher('sensors.js')
        await trigger(view).trigger('click')
        await flushPromises()

        expect(document.activeElement).toBe(items(view)[2].element)
    })

    it('moves through the entries with the arrow keys and wraps around', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')
        await flushPromises()

        await key(view, 'ArrowDown')
        expect(document.activeElement).toBe(items(view)[1].element)
        await key(view, 'End')
        expect(document.activeElement).toBe(items(view)[3].element)
        await key(view, 'ArrowDown')
        expect(document.activeElement).toBe(items(view)[0].element)
        await key(view, 'ArrowUp')
        expect(document.activeElement).toBe(items(view)[3].element)
        await key(view, 'Home')
        expect(document.activeElement).toBe(items(view)[0].element)
    })

    it('opens with the arrow down key on the button', async () => {
        const view = await mountSwitcher()
        const opener = trigger(view).element as HTMLElement
        opener.focus()

        await key(view, 'ArrowDown')
        await flushPromises()

        expect(items(view)).toHaveLength(4)
        expect(document.activeElement).toBe(items(view)[0].element)
    })

    it('closes with Escape and puts the focus back on the button', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')
        await flushPromises()

        await key(view, 'Escape')

        expect(items(view)).toHaveLength(0)
        expect(document.activeElement).toBe(trigger(view).element)
    })

    it('closes after a click outside, and when the focus leaves', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')
        document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
        await flushPromises()
        expect(items(view)).toHaveLength(0)

        await trigger(view).trigger('click')
        await view.get('.script-switcher').trigger('focusout', { relatedTarget: document.body })
        expect(items(view)).toHaveLength(0)
    })

    it('opens another script with a click and closes', async () => {
        const view = await mountSwitcher()
        await trigger(view).trigger('click')

        await items(view)[2].trigger('click')
        await flushPromises()

        expect(view.router.currentRoute.value.fullPath).toBe('/playground/sensors.js')
        expect(items(view)).toHaveLength(0)
    })
})
