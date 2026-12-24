import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import MetricCard from './MetricCard.vue'

type Props = InstanceType<typeof MetricCard>['$props']

function mountCard(props: Partial<Props>, slots: Record<string, string> = {}) {
    return mount(MetricCard, { props: { title: 'Kafka Messages', ...props }, slots })
}

describe('MetricCard', () => {
    it('shows the title and the value', () => {
        const wrapper = mountCard({ value: 12 })

        expect(wrapper.find('.card-title').text()).toBe('Kafka Messages')
        expect(wrapper.find('.card-text').text()).toBe('12')
    })

    it('renders the value slot instead of the value', () => {
        const wrapper = mountCard({ value: 12 }, { value: '<span class="custom">4 / 1</span>' })

        expect(wrapper.find('.card-text .custom').text()).toBe('4 / 1')
        expect(wrapper.find('.card-text').text()).toBe('4 / 1')
    })

    it('uses the given aria-live', () => {
        expect(mountCard({ value: 1, live: 'off' }).find('.card-text').attributes('aria-live')).toBe('off')
        expect(mountCard({ value: 1 }).find('.card-text').attributes('aria-live')).toBeUndefined()
    })

    it('shows the additional text with its label', () => {
        const wrapper = mountCard({ value: 1, additional: '2022-05-08', additionalLabel: 'Started at' })

        expect(wrapper.find('.card-additional').attributes('aria-label')).toBe('Started at')
        expect(wrapper.find('.card-additional').text()).toBe('2022-05-08')
    })
})
