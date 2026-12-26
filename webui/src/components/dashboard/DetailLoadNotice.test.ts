import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { ServiceLoadState } from '@/composables/service'
import DetailLoadNotice from './DetailLoadNotice.vue'

function mountNotice(state: ServiceLoadState, props: { hasData?: boolean, event?: boolean } = {}) {
    return mount(DetailLoadNotice, { props: { state, subject: 'Kafka message', ...props } })
}

describe('DetailLoadNotice', () => {
    it('shows nothing for an event that is ready', () => {
        expect(mountNotice({ status: 'ready' }).html()).toBe('<!--v-if-->')
    })

    it('shows the spinner while the event loads', () => {
        const wrapper = mountNotice({ status: 'loading' })

        expect(wrapper.find('.spinner-border').exists()).toBe(true)
        expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    })

    it('says that the subject is not found, with the note on the event store for an event', () => {
        const wrapper = mountNotice({ status: 'notFound' }, { event: true })

        expect(wrapper.get('h3').text()).toBe('Kafka message not found')
        expect(wrapper.text()).toContain('Mokapi keeps only the latest events')
        expect(wrapper.find('button').exists()).toBe(false)
    })

    it('says that the subject could not be loaded, with the reason, and asks the owner to try again', async () => {
        const wrapper = mountNotice({ status: 'failed', reason: 'Internal Server Error: boom' })

        const alert = wrapper.get('[role="alert"]')
        expect(alert.get('h3').text()).toBe('Kafka message could not be loaded')
        expect(alert.text()).toContain('Internal Server Error: boom')
        expect(wrapper.text()).not.toContain('not found')
        await alert.get('button').trigger('click')
        expect(wrapper.emitted('retry')).toHaveLength(1)
    })

    it('says that the data below is old when a reload failed and the view still shows the event', () => {
        const wrapper = mountNotice({ status: 'failed', reason: 'boom' }, { hasData: true })

        expect(wrapper.get('[role="alert"]').text()).toContain('What is shown below is the data of the last successful load.')
    })
})
