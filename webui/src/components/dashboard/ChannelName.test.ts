import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ChannelName from './ChannelName.vue'

function mountName(channel: { name: string, parameters?: unknown[], instances?: ChannelInstance[] }, noun = 'topic') {
    return mount(ChannelName, { props: { channel, noun } })
}

const instance = (name: string) => ({ name }) as ChannelInstance

describe('ChannelName', () => {
    it('shows the plain name of a channel without parameters', () => {
        const wrapper = mountName({ name: 'shop.orders' })

        expect(wrapper.text()).toBe('shop.orders')
        expect(wrapper.find('.badge').exists()).toBe(false)
    })

    it('shows the parameters of a template in color', () => {
        const wrapper = mountName({ name: 'orders.{region}.{type}', parameters: ['region', 'type'] })

        expect(wrapper.findAll('.channel-name .param').map(p => p.text())).toEqual(['{region}', '{type}'])
    })

    it('says how many topics a template has', () => {
        const name = 'orders.{region}'
        const label = (instances: ChannelInstance[]) => mountName({ name, parameters: ['region'], instances }).get('.badge').text()

        expect(label([])).toBe('no topics yet')
        expect(label([instance('orders.eu')])).toBe('1 topic')
        expect(label([instance('orders.eu'), instance('orders.us')])).toBe('2 topics')
    })

    it('calls an instance of a WebSocket template a path', () => {
        const wrapper = mountName({ name: '/chat/{id}', parameters: ['id'], instances: [instance('/chat/1')] }, 'path')

        expect(wrapper.get('.badge').text()).toBe('1 path')
    })

    it('has the template and the count in its text for a screen reader', () => {
        const host = document.createElement('a')
        mount(ChannelName, { props: { channel: { name: 'orders.{region}', parameters: ['region'], instances: [instance('orders.eu')] }, noun: 'topic' }, attachTo: host })

        expect(host.textContent?.replace(/\s+/g, ' ').trim()).toBe('Template orders.{region}, 1 topic')
    })

    // the gap is a space, not a margin: a badge that wraps to its own line starts at the edge like the name
    it('separates name and badge with a space instead of a margin', () => {
        const wrapper = mountName({ name: 'orders.{region}', parameters: ['region'] })

        expect(wrapper.get('.badge').classes()).not.toContain('ms-2')
        expect(wrapper.html()).toMatch(/<\/span>\s+<span class="badge/)
    })
})
