import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import TemplateName from './TemplateName.vue'

describe('TemplateName', () => {
    it('shows the name with the parameters marked', () => {
        const wrapper = mount(TemplateName, { props: { name: 'orders.{region}.{eventType}' } })

        expect(wrapper.text()).toBe('orders.{region}.{eventType}')
        expect(wrapper.findAll('.param').map(p => p.text())).toEqual(['{region}', '{eventType}'])
    })

    it('marks nothing in a name without parameters', () => {
        const wrapper = mount(TemplateName, { props: { name: 'orders' } })

        expect(wrapper.find('.param').exists()).toBe(false)
    })
})
