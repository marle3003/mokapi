import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { text } from '@/test-support/dom-queries'
import FailureBox from './FailureBox.vue'

const box = (status: string, reason: string) => mount(FailureBox, { props: { failure: { status, reason } } })

describe('FailureBox', () => {
    it('shows status and reason in the color of an error', () => {
        const wrapper = box('Rejected', 'unknown topic orders')

        expect(text(wrapper.get('strong').element)).toBe('Rejected')
        expect(text(wrapper.get('p').element)).toBe('unknown topic orders')
        expect(wrapper.classes()).toContain('error')
    })

    it('is a warning for a mistake of the client', () => {
        expect(box('404 Not Found', 'no matching endpoint found').classes()).toContain('warning')
    })

    it('shows the status alone without a reason', () => {
        const wrapper = box('Rejected', '')

        expect(wrapper.text()).toBe('Rejected')
        expect(wrapper.find('p').exists()).toBe(false)
    })
})
