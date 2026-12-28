import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import UndoToast from './UndoToast.vue'

describe('UndoToast', () => {
    it('says which script was deleted and offers Undo', async () => {
        const toast = mount(UndoToast, { props: { name: 'orders.ts' } })

        expect(toast.get('[role="status"]').text()).toBe('orders.ts deletedUndo')
        await toast.get('button').trigger('click')
        expect(toast.emitted('undo')).toHaveLength(1)
    })

    it('keeps an empty live region without a deleted script, so that the next one is announced', () => {
        const toast = mount(UndoToast, { props: { name: undefined } })

        expect(toast.get('[role="status"]').text()).toBe('')
        expect(toast.find('button').exists()).toBe(false)
    })
})
