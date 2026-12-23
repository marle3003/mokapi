import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed } from 'vue'
import { mount } from '@vue/test-utils'
import { templateOptions, type TemplateSources } from '@/composables/playground-templates'
import TemplateDialog from './TemplateDialog.vue'

const operation = (method: string, path: string) => ({ method, path, responses: [{ statusCode: '200', contents: [] }] }) as unknown as HttpOperation
const service = (name: string, items: string[]) => ({ name, items: items.map(item => ({ name: item })) }) as Service

const loaded = vi.hoisted(() => ({ sources: undefined as unknown, closed: vi.fn() }))

vi.mock('@/composables/dashboard', () => ({ useDashboard: () => ({ dashboard: { value: {} } }) }))
vi.mock('@/composables/playground-templates', async importOriginal => ({
    ...await importOriginal<typeof import('@/composables/playground-templates')>(),
    useTemplateOptions: () => ({
        options: computed(() => templateOptions(loaded.sources as TemplateSources)),
        isLoading: computed(() => false),
        close: loaded.closed,
    }),
}))
// the modal needs a browser layout
vi.mock('bootstrap', () => ({ Modal: class { show() {} hide() {} dispose() {} } }))

const petstore: TemplateSources = {
    http: [{ api: 'Petstore', operations: [operation('GET', '/pets'), operation('POST', '/pets'), operation('GET', '/pets/{id}')] }],
    kafka: [], mqtt: [service('Sensors', ['humidity'])], websocket: [],
}

function mountDialog(existing: string[] = []) {
    return mount(TemplateDialog, { props: { existing }, attachTo: document.body })
}

const radio = (dialog: ReturnType<typeof mountDialog>, title: string) =>
    dialog.findAll('.form-check').find(c => c.text() === title)!

describe('TemplateDialog', () => {
    beforeEach(() => {
        loaded.sources = petstore
        loaded.closed.mockReset()
        document.body.innerHTML = ''
    })

    it('lists the templates by group', () => {
        const dialog = mountDialog()

        expect(dialog.findAll('legend').map(l => l.text())).toEqual(['HTTP', 'Async protocols', 'Data'])
        expect(dialog.findAll('input[type=radio]')).toHaveLength(8)
    })

    it('shows one select per placeholder with the options of the loaded APIs', async () => {
        loaded.sources = { ...petstore, kafka: [service('Events', ['pets'])] }
        const dialog = mountDialog()
        await radio(dialog, 'Kafka message on an HTTP request').get('input').setValue(true)

        const selects = dialog.findAll('select')
        expect(selects).toHaveLength(2)
        expect(selects[0].findAll('option').map(o => o.text())).toEqual(['Petstore · GET /pets', 'Petstore · POST /pets', 'Petstore · GET /pets/{id}'])
        expect(selects[1].findAll('option').map(o => o.text())).toEqual(['Events · pets'])
    })

    it('disables a template without an option and names the reason as tooltip', () => {
        const dialog = mountDialog()

        const kafka = radio(dialog, 'Kafka message on an HTTP request')
        expect(kafka.get('input').attributes('disabled')).toBeDefined()
        expect(kafka.attributes('title')).toBe('no Kafka API loaded')
        expect(radio(dialog, 'WebSocket answer').attributes('title')).toBe('no WebSocket API loaded')
        const mqtt = radio(dialog, 'MQTT message every 10 s with every')
        expect(mqtt.get('input').attributes('disabled')).toBeUndefined()
        expect(mqtt.attributes('title')).toBeUndefined()
    })

    it('proposes the name of the template, made unique', async () => {
        const dialog = mountDialog(['change-response.ts', 'change-response-2.ts'])
        expect((dialog.get('#template-name').element as HTMLInputElement).value).toBe('change-response-3.ts')

        await radio(dialog, 'Middleware with use()').get('input').setValue(true)
        expect((dialog.get('#template-name').element as HTMLInputElement).value).toBe('middleware.ts')
    })

    it('creates the script of the picked options', async () => {
        const dialog = mountDialog()
        await dialog.get('#placeholder-operation').setValue('Petstore · POST /pets')
        await dialog.get('form').trigger('submit')

        const [name, source] = dialog.emitted('create')![0] as string[]
        expect(name).toBe('change-response.ts')
        expect(source).toContain("app.api('Petstore').http()")
        expect(source).toContain(".post('/pets'")
    })

    it('renders JavaScript for a name ending in .js', async () => {
        const dialog = mountDialog()
        await dialog.get('#template-name').setValue('mine.js')
        await dialog.get('form').trigger('submit')

        const [, source] = dialog.emitted('create')![0] as string[]
        expect(source).not.toContain('HttpRequest')
    })

    it('rejects an invalid name', async () => {
        const dialog = mountDialog()
        await dialog.get('#template-name').setValue('mine')
        await dialog.get('form').trigger('submit')

        expect(dialog.emitted('create')).toBeUndefined()
        expect(dialog.get('.invalid-feedback').text()).toContain('must end with .js or .ts')
    })

    it('closes the loaded APIs when it goes away', () => {
        mountDialog().unmount()

        expect(loaded.closed).toHaveBeenCalled()
    })
})
