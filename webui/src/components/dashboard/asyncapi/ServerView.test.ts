import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

// the Markdown of a description resolves relative links with the current route
vi.mock('@/router', () => ({
    useRoute: () => ({ query: {} }),
    useRouter: () => ({ currentRoute: { value: { path: '/dashboard' } } }),
}))

import ServerView from './ServerView.vue'

const server = {
    name: 'Broker',
    host: 'localhost:9092',
    protocol: 'kafka',
    title: 'Local broker',
    summary: 'For tests',
    description: 'Runs **inside** the mock.',
    tags: [{ name: 'env:test', description: 'This is for **tests**' }],
}

async function mountServer(props: Record<string, unknown> = {}) {
    const router = createRouter({ history: createMemoryHistory(), routes: viewlessRoutes([{ path: '/service/:service', name: 'service' }]) })
    await router.push('/service/Kafka%20World')
    const view = {
        server, type: 'Kafka', serviceLabel: 'Cluster', serviceName: 'Kafka World',
        serviceRoute: { name: 'service', params: { service: 'Kafka World' } },
        bindings: [['log.retention.bytes', '1 KB'], ['group.initial.rebalance.delay.ms', '5s']],
        ...props,
    }
    // the view has more than one root node: a host gives it a parent
    return mount(defineComponent({ render: () => h('div', [h(ServerView, view as never)]) }), { global: { plugins: [router] } })
}

describe('ServerView', () => {
    it('has no card: header, bindings and tags lie on the background', async () => {
        const wrapper = await mountServer()

        expect(wrapper.find('.card').exists()).toBe(false)
    })

    it('names the server, links the service and shows protocol and host', async () => {
        const info = region((await mountServer()).element, 'Info')

        expect(text(labelled(info, 'Server Name'))).toBe('Broker')
        expect(text(labelled(info, 'Type of API'))).toBe('Kafka')
        expect(text(labelled(info, 'Cluster'))).toBe('Kafka World')
        expect(info.querySelector('a')?.getAttribute('href')).toBe('/service/Kafka%20World')
        expect(text(labelled(info, 'Protocol'))).toBe('kafka')
        expect(text(labelled(info, 'Host'))).toBe('localhost:9092')
        expect(text(labelled(info, 'Title'))).toBe('Local broker')
        expect(text(labelled(info, 'Summary'))).toBe('For tests')
        expect(labelled(info, 'Description')!.innerHTML).toContain('<strong>inside</strong>')
    })

    it('calls the service as the protocol does', async () => {
        const info = region((await mountServer({ serviceLabel: 'Service' })).element, 'Info')

        expect(text(labelled(info, 'Service'))).toBe('Kafka World')
    })

    it('lists the bindings as the protocol formatted them', async () => {
        const wrapper = await mountServer()

        expect(tableRows(labelled(wrapper.element, 'Bindings')!)).toEqual([
            ['log.retention.bytes', '1 KB'], ['group.initial.rebalance.delay.ms', '5s'],
        ])
    })

    it('lists the tags with their description as Markdown', async () => {
        const wrapper = await mountServer()
        const tags = labelled(wrapper.element, 'Tags')!

        expect(tableRows(tags)).toEqual([['env:test', 'This is for tests']])
    })

    it('leaves out protocol, bindings and tags where the server has none', async () => {
        const wrapper = await mountServer({ server: { name: 'Broker', host: 'localhost:9092' }, bindings: [] })
        const view = wrapper.element

        expect(labelled(view, 'Protocol')).toBeUndefined()
        expect(labelled(view, 'Bindings')).toBeUndefined()
        expect(labelled(view, 'Tags')).toBeUndefined()
    })
})
