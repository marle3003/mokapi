import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { field, labelled, text } from '@/test-support/dom-queries'
import DetailFact from './DetailFact.vue'

describe('DetailFact', () => {
    it('shows the value below its label, named by it', () => {
        const wrapper = mount(DetailFact, { props: { label: 'Offset' }, slots: { default: '42' } })

        expect(text(field(wrapper.element, 'Offset'))).toBe('42')
        expect(text(labelled(wrapper.element, 'Offset'))).toBe('42')
    })

    it('gives two facts ids of their own', () => {
        const facts = mount(defineComponent({
            render: () => h('div', [h(DetailFact, { label: 'Offset' }, () => '1'), h(DetailFact, { label: 'Partition' }, () => '2')]),
        }))

        const ids = facts.findAll('p.label').map(label => label.attributes('id'))
        expect(new Set(ids).size).toBe(2)
    })
})
