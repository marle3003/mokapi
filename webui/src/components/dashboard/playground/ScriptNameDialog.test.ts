import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ScriptNameDialog from './ScriptNameDialog.vue'

// the modal needs a browser layout, hiding it tells the component as Bootstrap does
vi.mock('bootstrap', () => ({
    Modal: class {
        constructor(private el: HTMLElement) {}
        show() {}
        hide() { this.el.dispatchEvent(new Event('hidden.bs.modal')) }
        dispose() {}
    },
}))

type Props = Partial<InstanceType<typeof ScriptNameDialog>['$props']>

function mountDialog(props: Props = {}) {
    return mount(ScriptNameDialog, {
        props: { title: 'Empty script', action: 'Create', initial: 'script.ts', existing: ['orders.ts'], ...props },
        attachTo: document.body,
    })
}

const input = (dialog: ReturnType<typeof mountDialog>) => dialog.get('input[name="name"]')

describe('ScriptNameDialog', () => {
    beforeEach(() => {
        document.body.innerHTML = ''
    })

    it('has the title, the proposed name and a button with the action', () => {
        const dialog = mountDialog()

        expect(dialog.get('.modal-title').text()).toBe('Empty script')
        expect((input(dialog).element as HTMLInputElement).value).toBe('script.ts')
        expect(dialog.get('button[type=submit]').text()).toBe('Create')
    })

    it('carries the class that gives its field the accent focus ring', () => {
        expect(mountDialog().get('.modal').classes()).toContain('playground-dialog')
    })

    it('hands over a valid name', async () => {
        const dialog = mountDialog()
        await input(dialog).setValue('sensors.js')
        await dialog.get('form').trigger('submit')

        expect(dialog.emitted('submit')).toEqual([['sensors.js']])
    })

    it.each([
        ['mine', 'must end with .js or .ts'],
        ['orders.ts', 'A script named orders.ts already exists'],
    ])('rejects the name "%s" and says why', async (name, reason) => {
        const dialog = mountDialog()
        await input(dialog).setValue(name)
        await dialog.get('form').trigger('submit')

        expect(dialog.emitted('submit')).toBeUndefined()
        expect(input(dialog).classes()).toContain('is-invalid')
        expect(dialog.get('.invalid-feedback').text()).toContain(reason)
    })

    it('shows the notice of a rename that stops the script', () => {
        const dialog = mountDialog({ title: 'Rename script', action: 'Rename', initial: 'orders.ts', existing: [], notice: 'Renaming stops it.' })

        expect(dialog.get('[data-testid="name-notice"]').text()).toBe('Renaming stops it.')
        expect(mountDialog().find('[data-testid="name-notice"]').exists()).toBe(false)
    })
})
