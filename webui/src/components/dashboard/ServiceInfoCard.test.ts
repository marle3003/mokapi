import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { removeToolbarItem, useToolbarItem } from '@/composables/toolbar-items'
import { labelled, text } from '@/test-support/dom-queries'

const route = reactive<{ query: Record<string, string> }>({ query: {} })

// the Markdown of the description resolves relative links with the current route
vi.mock('@/router', () => ({
    useRoute: () => route,
    useRouter: () => ({ currentRoute: { value: { path: '/dashboard' } } }),
}))

import ServiceInfoCard from './ServiceInfoCard.vue'

const service = {
    name: 'Swagger Petstore',
    description: '',
    version: '1.0.7',
    contact: null,
    type: 'HTTP',
    metrics: {},
    configs: [],
} as Service

let itemIds: number[] = []

function addItems(onClick = vi.fn()) {
    itemIds = useToolbarItem(
        { label: 'OpenAPI specification', icon: 'bi-filetype-json', onClick },
        { label: 'Bruno collection', icon: 'bi-box-arrow-down', onClick },
    )
    return onClick
}

function mountCard(props: Partial<{ service: Service, type: string }> = {}) {
    return mount(ServiceInfoCard, { props: { service, ...props }, attachTo: document.body })
}

afterEach(() => {
    itemIds.forEach(removeToolbarItem)
    itemIds = []
    route.query = {}
    document.body.innerHTML = ''
})

describe('ServiceInfoCard header', () => {
    const documented = {
        ...service,
        description: 'Manage **pets**',
        contact: { name: 'API team', url: 'https://example.com', email: 'api@example.com' },
    } as Service

    it('is flat: no card around the header', () => {
        const wrapper = mountCard({ service: documented })

        expect(wrapper.find('.card').exists()).toBe(false)
        expect(wrapper.find('section').attributes('aria-label')).toBe('Info')
    })

    it('shows type badge, name, version, contact and Export in one row, the description below it', () => {
        addItems()
        const wrapper = mountCard({ service: documented })
        const root = wrapper.element

        const row = wrapper.find('[data-testid="service-name"]').element.parentElement!
        for (const element of [
            wrapper.find('[data-testid="service-type"]').element,
            labelled(root, 'Version')!,
            labelled(root, 'Contact')!,
            wrapper.find('.dropdown').element,
        ]) {
            expect(element.parentElement).toBe(row)
        }

        const description = labelled(root, 'Description')!
        expect(row.contains(description)).toBe(false)
        expect(row.compareDocumentPosition(description) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('names its values for assistive technology', () => {
        const root = mountCard({ service: documented }).element

        expect(text(labelled(root, 'Name'))).toBe('Swagger Petstore')
        expect(text(labelled(root, 'Version'))).toBe('1.0.7')
        expect(text(labelled(root, 'Description'))).toBe('Manage pets')
    })

    it('shows the given type instead of the type of the service', () => {
        const wrapper = mountCard({ type: 'Websocket' })

        expect(wrapper.find('[data-testid="service-type"]').text()).toBe('Websocket')
    })

    it('links the contact by name and by mail', () => {
        const links = labelled(mountCard({ service: documented }).element, 'Contact')!.querySelectorAll('a')

        expect(links).toHaveLength(2)
        expect(links[0].textContent).toBe('API team')
        expect(links[0].getAttribute('href')).toBe('https://example.com')
        expect(links[1].getAttribute('href')).toBe('mailto:api@example.com')
        expect(links[1].getAttribute('title')).toBe('api@example.com')
    })

    it('has no contact and no description to show for a service without them', () => {
        const root = mountCard().element

        expect(labelled(root, 'Contact')).toBeUndefined()
        expect(labelled(root, 'Description')).toBeUndefined()
    })
})

describe('ServiceInfoCard export button', () => {
    it('shows only the type badge without items', () => {
        const wrapper = mountCard()

        expect(wrapper.find('button').exists()).toBe(false)
        expect(wrapper.find('.dropdown').exists()).toBe(false)
        expect(wrapper.find('[data-testid="service-type"]').text()).toBe('HTTP')
    })

    it('shows a labeled Export button with an icon', () => {
        addItems()
        const button = mountCard().find('button.dropdown-toggle')

        expect(button.text()).toBe('Export')
        expect(button.find('i.bi-box-arrow-up').attributes('aria-hidden')).toBe('true')
    })

    it('lists the item labels as menu entries, right-aligned', () => {
        addItems()
        const wrapper = mountCard()

        const entries = wrapper.findAll('.dropdown-menu .dropdown-item').map(e => e.text())
        expect(entries).toEqual(['OpenAPI specification', 'Bruno collection'])
        expect(wrapper.find('.dropdown-menu').classes()).toContain('dropdown-menu-end')
    })

    it('replaces the kebab button', () => {
        addItems()
        const wrapper = mountCard()

        expect(wrapper.find('[aria-label^="Actions for"]').exists()).toBe(false)
        expect(wrapper.find('.card-toolbar').exists()).toBe(false)
    })

    it('shows the type badge in front of the service name, not in the Export menu', () => {
        addItems()
        const wrapper = mountCard()

        const badge = wrapper.find('[data-testid="service-type"]').element
        const name = wrapper.find('[data-testid="service-name"]').element
        expect(badge.nextElementSibling).toBe(name)
        expect(wrapper.find('.dropdown').element.contains(badge)).toBe(false)
        expect(wrapper.find('[data-testid="service-name"]').text()).toBe('Swagger Petstore')
    })

    it('runs onClick once per click on an entry', async () => {
        const onClick = addItems()
        const wrapper = mountCard()

        await wrapper.findAll('.dropdown-item')[1].trigger('click')

        expect(onClick).toHaveBeenCalledTimes(1)
    })
})

describe('ServiceInfoCard demo=bruno', () => {
    it('opens the dropdown and highlights Bruno collection', async () => {
        addItems()
        route.query = { demo: 'bruno' }
        const wrapper = mountCard()
        await flushPromises()

        expect(wrapper.find('.dropdown-menu').classes()).toContain('show')
        const highlighted = wrapper.findAll('.menu-highlight').map(e => e.text())
        expect(highlighted).toEqual(['Bruno collection'])
    })

    it('highlights nothing for another demo value', async () => {
        addItems()
        route.query = { demo: 'other' }
        const wrapper = mountCard()
        await flushPromises()

        expect(wrapper.find('.dropdown-menu').classes()).not.toContain('show')
        expect(wrapper.find('.menu-highlight').exists()).toBe(false)
    })
})
