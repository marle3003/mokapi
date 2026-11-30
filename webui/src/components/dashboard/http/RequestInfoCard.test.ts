import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { field, hasElementWithText, text } from '@/test-support/dom-queries'

vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => ({ value: name }) }))

import RequestInfoCard from './RequestInfoCard.vue'

const RouterLinkStub = {
    props: ['to'],
    template: '<a :href="JSON.stringify(to)"><slot /></a>',
}

function petstoreEvent(traits: Record<string, string> = {}): ServiceEvent {
    return {
        id: 'e1',
        traits: { namespace: 'http', name: 'Swagger Petstore', path: '/pet/{petId}', method: 'GET', ...traits },
        time: '2023-02-14T10:00:00.000000+01:00',
        data: {
            request: { method: 'GET', url: 'http://localhost/v2/pet/10' },
            response: { statusCode: 200, headers: {}, size: 64 },
            duration: 12,
            clientIP: '10.0.0.5',
        },
    } as unknown as ServiceEvent
}

function mountCard(event: ServiceEvent) {
    return mount(RequestInfoCard, { props: { event }, global: { stubs: { RouterLink: RouterLinkStub } } })
}

describe('RequestInfoCard', () => {
    it('shows the matched operation as a link to its endpoint', () => {
        const card = mountCard(petstoreEvent()).element

        const link = field(card, 'Operation')!
        expect(text(link)).toBe('GET /pet/{petId}')
        expect(link.querySelector('.badge.operation.get')?.textContent).toBe('GET')
        expect(JSON.parse(link.getAttribute('href')!)).toEqual({
            name: 'httpEndpoint',
            params: { service: 'Swagger Petstore', endpoint: ['pet', '{petId}', 'get'] },
        })
    })

    it('shows the API name as a link to the API', () => {
        const card = mountCard(petstoreEvent()).element

        const link = field(card, 'API')!
        expect(text(link)).toBe('Swagger Petstore')
        expect(JSON.parse(link.getAttribute('href')!)).toMatchObject({
            name: 'httpService',
            params: { service: 'Swagger Petstore' },
        })
    })

    it('has no Specification field', () => {
        const card = mountCard(petstoreEvent()).element

        expect(hasElementWithText(card, 'Specification')).toBe(false)
    })

    it('hides the operation but keeps the API without path and method', () => {
        const card = mountCard(petstoreEvent({ path: '', method: '' })).element

        expect(field(card, 'Operation')).toBeUndefined()
        expect(text(field(card, 'API'))).toBe('Swagger Petstore')
    })
})
