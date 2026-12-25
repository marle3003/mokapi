import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StateMessage from './StateMessage.vue'

describe('StateMessage', () => {
    it('shows the title and what the slot brings', () => {
        const wrapper = mount(StateMessage, {
            props: { title: 'No match for "pet"' },
            slots: { default: '<p>Nothing here.</p><button>Clear filter</button>' },
        })

        expect(wrapper.get('h3').text()).toBe('No match for "pet"')
        expect(wrapper.get('p').text()).toBe('Nothing here.')
        expect(wrapper.get('button').text()).toBe('Clear filter')
    })

    it('has no role unless one is given', () => {
        expect(mount(StateMessage, { props: { title: 'Empty' } }).attributes('role')).toBeUndefined()
    })

    it('announces a failure with the role it is given', () => {
        const wrapper = mount(StateMessage, { props: { title: 'Paths could not be loaded', role: 'alert' } })

        expect(wrapper.attributes('role')).toBe('alert')
    })
})
