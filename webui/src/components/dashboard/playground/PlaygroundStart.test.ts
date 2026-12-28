import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { templateOptions, type TemplateSources } from '@/composables/playground-templates'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import type { ScriptSummary } from '@/composables/playground-drafts'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the modal needs a browser layout, hiding it tells the component as Bootstrap does
vi.mock('bootstrap', () => ({
    Modal: class {
        constructor(private el: HTMLElement) {}
        show() {}
        hide() { this.el.dispatchEvent(new Event('hidden.bs.modal')) }
        dispose() {}
    },
}))

const loaded = vi.hoisted(() => ({ sources: undefined as unknown }))
vi.mock('@/composables/playground-templates', async importOriginal => ({
    ...await importOriginal<typeof import('@/composables/playground-templates')>(),
    useTemplateOptions: () => ({
        options: computed(() => templateOptions(loaded.sources as TemplateSources)),
        isLoading: computed(() => false),
        close: vi.fn(),
    }),
}))

const operation = (method: string, path: string) => ({ method, path, responses: [{ statusCode: '200', contents: [] }] }) as unknown as HttpOperation
const petstore: TemplateSources = {
    http: [{ api: 'Petstore', operations: [operation('GET', '/pets'), operation('POST', '/pets')] }],
    kafka: [], mqtt: [], websocket: [],
}

const running: ScriptSummary = { name: 'orders.ts', status: 'running', changed: false }

let api: typeof import('@/test-support/playground-dashboard-api')
let PlaygroundStart: typeof import('./PlaygroundStart.vue').default
const mounted: VueWrapper[] = []

async function mountStart(scripts: ScriptSummary[]) {
    const { wrapper, router } = await api.mountAt(PlaygroundStart, { scripts }, '/playground')
    mounted.push(wrapper)
    return Object.assign(wrapper, { router })
}

type View = VueWrapper
const rows = (view: View) => view.findAll('[aria-label="Your scripts"] li')
const templates = (view: View) => view.findAll('button.playground-template')
const template = (view: View, title: string) => templates(view).find(t => t.text().startsWith(title))!

describe('PlaygroundStart', () => {
    beforeEach(async () => {
        loaded.sources = petstore
        api = await loadPlaygroundDashboard()
        PlaygroundStart = (await import('./PlaygroundStart.vue')).default
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
        resetDashboard()
    })

    describe('your scripts', () => {
        it('lists each script as a link to its address, with its status', async () => {
            const view = await mountStart([{ name: 'sensors.js', status: 'stopped', changed: false }, running])

            expect(rows(view).map(r => r.get('a').text())).toEqual(['orders.ts', 'sensors.js'])
            expect(rows(view)[0].get('a').attributes('href')).toBe('/playground/orders.ts')
            expect(rows(view).map(r => r.get('.script-status').text())).toEqual(['running', 'stopped'])
        })

        it('says changed for a script that differs from the running version', async () => {
            const view = await mountStart([{ name: 'sensors.js', status: 'running', changed: false }, { ...running, changed: true }])

            expect(rows(view)[0].text()).toContain('changed')
            expect(rows(view)[1].text()).not.toContain('changed')
        })

        it('names the reason below a failed script, with its line', async () => {
            const view = await mountStart([{ name: 'pricing.js', status: 'error', changed: false, reason: 'Line 2: SyntaxError: Unexpected token =' }])

            expect(rows(view)[0].get('.script-reason').text()).toBe('Line 2: SyntaxError: Unexpected token =')
            expect(rows(view)[0].get('.script-status').text()).toBe('failed')
        })

        it('cuts a long list so the templates stay in sight, and opens and closes it', async () => {
            const many = Array.from({ length: 22 }, (_, i): ScriptSummary => ({ name: `s${i + 1}.js`, status: 'running', changed: false }))
            const view = await mountStart(many)
            const toggle = view.get('button[aria-expanded]')

            expect(rows(view)).toHaveLength(5)
            expect(toggle.text()).toBe('Show all 22 scripts')
            expect(toggle.attributes('aria-expanded')).toBe('false')

            await toggle.trigger('click')
            expect(rows(view)).toHaveLength(22)
            expect(toggle.text()).toBe('Show less')
            expect(toggle.attributes('aria-expanded')).toBe('true')

            await toggle.trigger('click')
            expect(rows(view)).toHaveLength(5)
        })

        it('is still open after the way back from a script', async () => {
            const many = Array.from({ length: 7 }, (_, i): ScriptSummary => ({ name: `s${i + 1}.js`, status: 'running', changed: false }))
            const view = await mountStart(many)
            await view.get('button[aria-expanded]').trigger('click')
            view.unmount()
            mounted.length = 0

            expect(rows(await mountStart(many))).toHaveLength(7)
        })

        it('has no button for a short list', async () => {
            const view = await mountStart([running])

            expect(view.find('button[aria-expanded]').exists()).toBe(false)
        })

        it('has no list without scripts, the templates stay', async () => {
            const view = await mountStart([])

            expect(view.find('[aria-label="Your scripts"]').exists()).toBe(false)
            expect(view.text()).not.toContain('Your scripts')
            expect(templates(view)).toHaveLength(8)
        })
    })

    describe('templates', () => {
        it('shows the three groups with the description of each template', async () => {
            const view = await mountStart([])

            expect(view.findAll('.playground-template-group h4').map(h => h.text())).toEqual(['HTTP', 'Async protocols', 'Data'])
            expect(template(view, 'Middleware with use()').text()).toContain('Run code for every request of an API')
        })

        it('disables a template without a matching API and says why instead of its description', async () => {
            const view = await mountStart([])

            const websocket = template(view, 'WebSocket answer')
            expect(websocket.attributes('disabled')).toBeDefined()
            expect(websocket.text()).toContain('No WebSocket API loaded')
            expect(websocket.text()).not.toContain('Answer every message')
            expect(template(view, 'Middleware with use()').attributes('disabled')).toBeUndefined()
        })
    })

    describe('new scripts', () => {
        it('asks for a name after Empty script and hands over the new script without source', async () => {
            const view = await mountStart([running])
            await view.findAll('button').find(b => b.text() === 'Empty script')!.trigger('click')

            const dialog = view.get('.modal')
            expect((dialog.get('input[name="name"]').element as HTMLInputElement).value).toBe('script.ts')
            await dialog.get('input[name="name"]').setValue('devices.js')
            await dialog.get('form').trigger('submit')

            expect(view.emitted('create')).toEqual([['devices.js', '']])
            await flushPromises()
            expect(view.find('.modal').exists()).toBe(false)
        })

        it('does not accept the name of an existing script', async () => {
            const view = await mountStart([running])
            await view.findAll('button').find(b => b.text() === 'Empty script')!.trigger('click')

            await view.get('input[name="name"]').setValue('orders.ts')
            await view.get('.modal form').trigger('submit')

            expect(view.get('.invalid-feedback').text()).toContain('already exists')
            expect(view.emitted('create')).toBeUndefined()
        })

        it('asks for target and name after a template and hands over its script', async () => {
            const view = await mountStart([running])
            await template(view, 'Middleware with use()').trigger('click')

            expect(view.get('.modal-title').text()).toBe('Middleware with use()')
            await view.get('.modal form').trigger('submit')

            const [name, source] = view.emitted('create')![0] as string[]
            expect(name).toBe('middleware.ts')
            expect(source).toContain("app.api('Petstore').http()")
        })
    })
})
