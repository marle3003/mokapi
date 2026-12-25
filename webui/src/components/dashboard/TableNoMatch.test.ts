import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import TableNoMatch from './TableNoMatch.vue'

describe('TableNoMatch', () => {
    it('names the text nothing matched, in straight quotes', () => {
        const wrapper = mount(TableNoMatch, { props: { text: 'pets' } })

        expect(wrapper.get('h3').text()).toBe('No match for "pets"')
    })

    it('offers to clear the filter', async () => {
        const wrapper = mount(TableNoMatch, { props: { text: 'pets' } })

        await wrapper.get('button').trigger('click')

        expect(wrapper.get('button').text()).toBe('Clear filter')
        expect(wrapper.emitted('clear')).toHaveLength(1)
    })
})
