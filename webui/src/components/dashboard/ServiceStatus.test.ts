import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { tableRows, text } from '@/test-support/dom-queries'
import ServiceStatus from './ServiceStatus.vue'

const errors = [{ message: 'schema of /pets is invalid' }, { message: 'unknown $ref' }] as Error[]

describe('ServiceStatus', () => {
    it('shows nothing without errors', () => {
        expect(mount(ServiceStatus).find('section').exists()).toBe(false)
        expect(mount(ServiceStatus, { props: { errors: [] } }).find('section').exists()).toBe(false)
    })

    it('lists the errors of the specification in a region named Errors', () => {
        const wrapper = mount(ServiceStatus, { props: { errors } })

        const heading = wrapper.get('h2')
        expect(heading.text()).toBe('Errors')
        expect(wrapper.get('section').attributes('aria-labelledby')).toBe(heading.attributes('id'))
        expect(wrapper.get('table').attributes('aria-labelledby')).toBe(heading.attributes('id'))
        expect(tableRows(wrapper.get('table').element)).toEqual([['schema of /pets is invalid'], ['unknown $ref']])
        expect(text(wrapper.get('th').element)).toBe('Message')
    })

    it('is flat: no card around the errors', () => {
        const wrapper = mount(ServiceStatus, { props: { errors } })

        expect(wrapper.find('.card').exists()).toBe(false)
    })
})
