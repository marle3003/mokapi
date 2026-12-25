import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import TableFilter from './TableFilter.vue'

describe('TableFilter', () => {
    it('is a search field named after what it filters', () => {
        const input = mount(TableFilter, { props: { noun: 'paths', modelValue: '' } }).get('input')

        expect(input.attributes('type')).toBe('search')
        expect(input.attributes('aria-label')).toBe('Filter paths')
        expect(input.attributes('placeholder')).toBe('Filter paths')
    })

    it('shows the text and reports what the user types', async () => {
        const wrapper = mount(TableFilter, { props: { noun: 'topics', modelValue: 'orders' } })
        const input = wrapper.get('input')
        expect((input.element as HTMLInputElement).value).toBe('orders')

        await input.setValue('orders.us')

        expect(wrapper.emitted('update:modelValue')).toEqual([['orders.us']])
    })
})
