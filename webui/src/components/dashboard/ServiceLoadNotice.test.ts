import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { ServiceLoadState } from '@/composables/service'
import ServiceLoadNotice from './ServiceLoadNotice.vue'

function mountNotice(state: ServiceLoadState, props: { hasService?: boolean, subject?: string } = {}) {
    return mount(ServiceLoadNotice, { props: { state, serviceName: 'Petstore', ...props } })
}

describe('ServiceLoadNotice', () => {
    it('shows nothing for a service that is ready', () => {
        expect(mountNotice({ status: 'ready' }).html()).toBe('<!--v-if-->')
    })

    it('says that the service is loading', () => {
        const wrapper = mountNotice({ status: 'loading' })

        expect(wrapper.get('[role="status"]').text()).toBe('Loading service...')
    })

    it('says that the service is unknown, with its name', () => {
        const wrapper = mountNotice({ status: 'notFound' })

        expect(wrapper.get('h3').text()).toBe('Service "Petstore" not found')
        expect(wrapper.text()).toContain('Mokapi has no service with this name')
        expect(wrapper.find('button').exists()).toBe(false)
    })

    it('names what could not be loaded, why, and offers to try again', async () => {
        const wrapper = mountNotice({ status: 'failed', reason: 'Error: Internal Server Error: boom' })

        const alert = wrapper.get('[role="alert"]')
        expect(alert.get('h3').text()).toBe('Service "Petstore" could not be loaded')
        expect(alert.text()).toContain('Error: Internal Server Error: boom')

        await alert.get('button').trigger('click')
        expect(wrapper.emitted('retry')).toHaveLength(1)
    })

    it('tells that the data below is the old one while a service is still shown', () => {
        const withData = mountNotice({ status: 'failed', reason: 'boom' }, { hasService: true })
        const withoutData = mountNotice({ status: 'failed', reason: 'boom' })

        expect(withData.text()).toContain('The service below shows the data of the last successful load.')
        expect(withoutData.text()).not.toContain('last successful load')
    })

    describe('for something else than a service (subject)', () => {
        const subject = 'the operations of "/pet"'

        it('says what is loading', () => {
            expect(mountNotice({ status: 'loading' }, { subject }).get('[role="status"]').text()).toBe('Loading the operations of "/pet"...')
        })

        it('names what could not be loaded, why, and offers to try again', async () => {
            const wrapper = mountNotice({ status: 'failed', reason: 'Error: Internal Server Error: boom' }, { subject })

            const alert = wrapper.get('[role="alert"]')
            expect(alert.get('h3').text()).toBe('The operations of "/pet" could not be loaded')
            expect(alert.text()).toContain('Error: Internal Server Error: boom')
            await alert.get('button').trigger('click')
            expect(wrapper.emitted('retry')).toHaveLength(1)
        })

        it('tells that what is shown below is the old data', () => {
            const text = mountNotice({ status: 'failed', reason: 'boom' }, { subject, hasService: true }).text()

            expect(text).toContain('What is shown below is the data of the last successful load.')
            expect(text).not.toContain('The service below')
        })
    })
})
