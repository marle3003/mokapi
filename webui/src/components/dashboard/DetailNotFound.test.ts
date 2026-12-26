import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { text } from '@/test-support/dom-queries'
import DetailNotFound from './DetailNotFound.vue'

describe('DetailNotFound', () => {
    it('says what is not found', () => {
        const wrapper = mount(DetailNotFound, { props: { subject: 'Kafka topic "orders"' } })

        expect(text(wrapper.get('h3').element)).toBe('Kafka topic "orders" not found')
    })

    it('explains that an event is gone when Mokapi keeps no more', () => {
        const wrapper = mount(DetailNotFound, { props: { subject: 'Kafka message', event: true } })

        expect(text(wrapper.element)).toContain('Mokapi keeps only the latest events')
        expect(wrapper.get('a').attributes('href')).toBe('/docs/configuration/static/cli-flags#event-store-default-size')
    })

    it('explains that a service part may have been removed', () => {
        const wrapper = mount(DetailNotFound, { props: { subject: 'Kafka topic "orders"' } })

        expect(text(wrapper.element)).toContain('removed or renamed')
    })
})
