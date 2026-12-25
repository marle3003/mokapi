import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { text } from '@/test-support/dom-queries'
import DetailSection from './DetailSection.vue'

describe('DetailSection', () => {
    it('is a region named by its title, with the content below it', () => {
        const wrapper = mount(DetailSection, { props: { title: 'Members' }, slots: { default: '<p>julie</p>' } })

        expect(text(wrapper.get('h2').element)).toBe('Members')
        expect(wrapper.element.getAttribute('aria-labelledby')).toBe(wrapper.get('h2').attributes('id'))
        expect(text(wrapper.element)).toBe('Membersjulie')
    })

    it('says why there is nothing to show instead of an empty table', () => {
        const wrapper = mount(DetailSection, { props: { title: 'Headers', empty: 'This message has no headers.' }, slots: { default: '<table></table>' } })

        expect(text(wrapper.element)).toBe('HeadersThis message has no headers.')
        expect(wrapper.find('table').exists()).toBe(false)
    })
})
