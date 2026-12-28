import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { playgroundTemplates, templateOptions, type TemplateSources } from '@/composables/playground-templates'
import TemplateDialog from './TemplateDialog.vue'

const operation = (method: string, path: string) => ({ method, path, responses: [{ statusCode: '200', contents: [] }] }) as unknown as HttpOperation
const service = (name: string, items: string[]) => ({ name, items: items.map(item => ({ name: item })) }) as Service

// the modal needs a browser layout, hiding it tells the component as Bootstrap does
vi.mock('bootstrap', () => ({
    Modal: class {
        constructor(private el: HTMLElement) {}
        show() {}
        hide() { this.el.dispatchEvent(new Event('hidden.bs.modal')) }
        dispose() {}
    },
}))

const petstore: TemplateSources = {
    http: [{ api: 'Petstore', operations: [operation('GET', '/pets'), operation('POST', '/pets'), operation('GET', '/pets/{id}')] }],
    kafka: [], mqtt: [service('Sensors', ['humidity'])], websocket: [],
}

const template = (id: string) => playgroundTemplates.find(t => t.id === id)!

function mountDialog(id = 'change-response', existing: string[] = [], sources: TemplateSources = petstore) {
    const options = templateOptions(sources)
    return mount(TemplateDialog, { props: { template: template(id), options, existing }, attachTo: document.body })
}

describe('TemplateDialog', () => {
    beforeEach(() => {
        document.body.innerHTML = ''
    })

    it('has the title of the template', () => {
        expect(mountDialog().get('.modal-title').text()).toBe('Change the response (status, data)')
    })

    it('carries the class that gives its fields the accent focus ring', () => {
        expect(mountDialog().get('.modal').classes()).toContain('playground-dialog')
    })

    it('shows one select per placeholder with the options of the loaded APIs', () => {
        const dialog = mountDialog('kafka-on-request', [], { ...petstore, kafka: [service('Events', ['pets'])] })

        const selects = dialog.findAll('select')
        expect(selects).toHaveLength(2)
        expect(selects[0].findAll('option').map(o => o.text())).toEqual(['Petstore · GET /pets', 'Petstore · POST /pets', 'Petstore · GET /pets/{id}'])
        expect(selects[1].findAll('option').map(o => o.text())).toEqual(['Events · pets'])
    })

    it('names the reason and can not create when the APIs it needs are gone', () => {
        const dialog = mountDialog('kafka-on-request')

        expect(dialog.get('[data-testid="template-reason"]').text()).toBe('Not available: No Kafka API loaded')
        expect(dialog.find('select').exists()).toBe(false)
        expect(dialog.get('button[type=submit]').attributes('disabled')).toBeDefined()
    })

    it('proposes the name of the template, made unique', () => {
        const dialog = mountDialog('change-response', ['change-response.ts', 'change-response-2.ts'])

        expect((dialog.get('#template-name').element as HTMLInputElement).value).toBe('change-response-3.ts')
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
})
