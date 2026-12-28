import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import type { DraftStatus } from '@/composables/playground-drafts'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/playground-dashboard-api')
let ScriptHeader: typeof import('./ScriptHeader.vue').default
const mounted: VueWrapper[] = []

async function mountHeader(props: { status?: DraftStatus, canRun?: boolean, busy?: boolean } = {}) {
    const { wrapper } = await api.mountAt(ScriptHeader, {
        name: 'orders.ts',
        status: 'stopped',
        canRun: true,
        busy: false,
        scripts: [{ name: 'orders.ts', status: props.status ?? 'stopped', changed: false }],
        ...props,
    }, '/playground/orders.ts')
    document.body.append(wrapper.element)
    mounted.push(wrapper)
    return wrapper
}

type View = VueWrapper
// the name of a button: the label or its text, without the shortcut that Run shows
const nameOf = (b: ReturnType<View['findAll']>[number]) => b.attributes('aria-label') ?? b.text().replace(b.find('.script-shortcut').exists() ? b.get('.script-shortcut').text() : '', '').trim()
const button = (view: View, name: string) => view.findAll('button').find(b => nameOf(b) === name)
const buttonNames = (view: View) => view.findAll('.script-actions > button').map(nameOf)
const menuButton = (view: View) => view.get('.script-actions button[aria-haspopup="menu"]')
const menuItems = (view: View) => view.findAll('.script-actions [role="menuitem"]')

describe('ScriptHeader', () => {
    beforeEach(async () => {
        api = await loadPlaygroundDashboard()
        ScriptHeader = (await import('./ScriptHeader.vue')).default
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
        resetDashboard()
    })

    it('leads back to the start page and shows the name and the status', async () => {
        const view = await mountHeader({ status: 'running' })

        expect(view.get('a.script-back').attributes('href')).toBe('/playground')
        expect(view.get('.script-switcher button').text()).toBe('orders.ts')
        expect(view.get('.script-header > .script-status').text()).toBe('running')
    })

    describe('buttons', () => {
        it('shows the shortcut in Run for the eye only, the name of the button stays Run', async () => {
            const view = await mountHeader({ status: 'stopped' })
            const run = view.get('.script-run')

            expect(run.get('.script-shortcut').text()).toMatch(/^(Ctrl|⌘) Enter$/)
            expect(run.get('.script-shortcut').attributes('aria-hidden')).toBe('true')
            expect(run.attributes('aria-keyshortcuts')).toBe('Control+Enter Meta+Enter')
        })

        it('offers Run, download and the menu, but no Stop, for a stopped script', async () => {
            const view = await mountHeader({ status: 'stopped' })

            expect(buttonNames(view)).toEqual(['Run', 'Download', 'More actions'])
        })

        it.each<DraftStatus>(['running', 'error'])('offers Run again and Stop for a %s script', async (status) => {
            const view = await mountHeader({ status })

            expect(buttonNames(view)).toEqual(['Run again', 'Stop', 'Download', 'More actions'])
        })

        it('tells what the user clicked', async () => {
            const view = await mountHeader({ status: 'running' })

            await button(view, 'Run again')!.trigger('click')
            await button(view, 'Stop')!.trigger('click')
            await button(view, 'Download')!.trigger('click')

            expect(Object.keys(view.emitted())).toEqual(expect.arrayContaining(['run', 'stop', 'download']))
            expect(view.emitted('run')).toHaveLength(1)
        })

        it('disables Run and Stop, not the download, when scripts can not run', async () => {
            const view = await mountHeader({ status: 'running', canRun: false })

            expect(button(view, 'Run again')!.attributes('disabled')).toBeDefined()
            expect(button(view, 'Stop')!.attributes('disabled')).toBeDefined()
            expect(button(view, 'Download')!.attributes('disabled')).toBeUndefined()
            expect(menuButton(view).attributes('disabled')).toBeUndefined()
        })

        it('disables Run, Stop and the entries of the menu while an action is running', async () => {
            const view = await mountHeader({ status: 'running', busy: true })

            expect(button(view, 'Run again')!.attributes('disabled')).toBeDefined()
            expect(button(view, 'Stop')!.attributes('disabled')).toBeDefined()
            await menuButton(view).trigger('click')
            expect(menuItems(view).map(i => i.attributes('disabled'))).toEqual(['', ''])
        })
    })

    describe('menu', () => {
        it('has Rename and Delete for a stopped script', async () => {
            const view = await mountHeader({ status: 'stopped' })
            expect(menuButton(view).attributes('aria-expanded')).toBe('false')

            await menuButton(view).trigger('click')

            expect(menuButton(view).attributes('aria-expanded')).toBe('true')
            expect(menuItems(view).map(i => i.text())).toEqual(['Rename', 'Delete'])
        })

        it('says Stop and delete for a script that is not stopped', async () => {
            const view = await mountHeader({ status: 'running' })
            await menuButton(view).trigger('click')

            expect(menuItems(view).map(i => i.text())).toEqual(['Rename', 'Stop and delete'])
        })

        it('tells which entry was chosen and closes', async () => {
            const view = await mountHeader()
            await menuButton(view).trigger('click')
            await menuItems(view)[0].trigger('click')
            await menuButton(view).trigger('click')
            await menuItems(view)[1].trigger('click')

            expect(view.emitted('rename')).toHaveLength(1)
            expect(view.emitted('delete')).toHaveLength(1)
            expect(menuItems(view)).toHaveLength(0)
        })

        it('moves with the arrow keys, closes with Escape and puts the focus back on the button', async () => {
            const view = await mountHeader()
            await menuButton(view).trigger('click')
            await flushPromises()
            expect(document.activeElement).toBe(menuItems(view)[0].element)

            await view.get('.script-actions').trigger('keydown', { key: 'ArrowDown' })
            expect(document.activeElement).toBe(menuItems(view)[1].element)
            await view.get('.script-actions').trigger('keydown', { key: 'ArrowDown' })
            expect(document.activeElement).toBe(menuItems(view)[0].element)

            await view.get('.script-actions').trigger('keydown', { key: 'Escape' })
            expect(menuItems(view)).toHaveLength(0)
            expect(document.activeElement).toBe(menuButton(view).element)
        })
    })
})
