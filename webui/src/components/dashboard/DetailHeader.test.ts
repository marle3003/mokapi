import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import { labelled, text } from '@/test-support/dom-queries'

// the Markdown of a description resolves relative links with the current route
vi.mock('@/router', () => ({
    useRoute: () => ({ query: {} }),
    useRouter: () => ({ currentRoute: { value: { path: '/dashboard' } }, resolve: (to: string) => ({ fullPath: to }) }),
}))

import DetailHeader from './DetailHeader.vue'
import DetailFact from './DetailFact.vue'

let wrapper: ReturnType<typeof mount> | undefined

afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
})

function mountHeader(props: Record<string, unknown> = {}, slots: Record<string, () => unknown> = {}) {
    wrapper = mount(DetailHeader, { props: { kind: 'Topic', name: 'orders', ...props }, slots: slots as never })
    return wrapper.element
}

describe('DetailHeader', () => {
    it('is the region Info with the name, named by its kind', () => {
        const header = mountHeader({ type: 'Kafka' })

        expect(header.getAttribute('aria-label')).toBe('Info')
        expect(text(labelled(header, 'Topic'))).toBe('orders')
        expect(text(labelled(header, 'Type of API'))).toBe('Kafka')
    })

    // the list of the service has no star, the topic has one beside its title
    it('has the star that pins the view beside the badge of the protocol', () => {
        const header = mountHeader({ type: 'Kafka', pin: { to: '/dashboard/kafka/service/Orders/topics/orders', label: 'orders' } })

        const star = header.querySelector('button[aria-label="Pin orders"]')!
        expect(star.parentElement?.contains(header.querySelector('.badge'))).toBe(true)
        expect(star.getAttribute('aria-pressed')).toBe('false')
    })

    it('has no star unless the view says what to pin', () => {
        const header = mountHeader({ type: 'Kafka' })

        expect(header.querySelector('.pin-button')).toBeNull()
    })

    it('names the region as the view asks, e.g. Meta for a message', () => {
        const header = mountHeader({ label: 'Meta' })

        expect(header.getAttribute('aria-label')).toBe('Meta')
    })

    it('has no badge without a type', () => {
        const header = mountHeader()

        expect(header.querySelector('.badge')).toBeNull()
    })

    it('shows a name of its own in place of the plain one', () => {
        const header = mountHeader({ name: undefined }, { name: () => h('span', { class: 'param' }, '{region}') })

        expect(text(labelled(header, 'Topic'))).toBe('{region}')
    })

    it('shows title, summary and description only where the specification has them', () => {
        const none = mountHeader()
        expect(labelled(none, 'Title')).toBeUndefined()
        expect(labelled(none, 'Summary')).toBeUndefined()
        expect(labelled(none, 'Description')).toBeUndefined()
        wrapper?.unmount()

        const all = mountHeader({ title: 'Order created', summary: 'An order was created.', description: 'Sent **once** per order.' })
        expect(text(labelled(all, 'Title'))).toBe('Order created')
        expect(text(labelled(all, 'Summary'))).toBe('An order was created.')
        expect(labelled(all, 'Description')!.innerHTML).toContain('<strong>once</strong>')
    })

    it('shows the facts of the slot as labelled values', () => {
        const header = mountHeader({}, { default: () => [h(DetailFact, { label: 'Cluster' }, () => 'Kafka World'), h(DetailFact, { label: 'State' }, () => 'Stable')] })

        expect(text(labelled(header, 'Cluster'))).toBe('Kafka World')
        expect(text(labelled(header, 'State'))).toBe('Stable')
    })

    it('can hold the facts of a view without a name of its own', () => {
        const header = mountHeader({ kind: undefined, name: undefined }, { default: () => h(DetailFact, { label: 'Time' }, () => '12:00') })

        expect(header.querySelector('h1')).toBeNull()
        expect(text(labelled(header, 'Time'))).toBe('12:00')
    })

    it('lets a long name break after a slash or a dot, not inside a word', () => {
        const header = mountHeader({ name: 'home/livingroom/temperature' })

        expect(header.querySelector('h1')!.innerHTML).toContain('home/<wbr>livingroom/<wbr>temperature<wbr>')
        expect(text(labelled(header, 'Topic'))).toBe('home/livingroom/temperature')
    })
})
