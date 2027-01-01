import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { field, hasElementWithText, text } from '@/test-support/dom-queries'

vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
// the header renders the markdown of a description, which loads the router
vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
const getConfig = vi.fn()
vi.mock('@/composables/dashboard', async () => {
    const { ref } = await import('vue')
    return {
        getRouteName: (name: string) => ({ value: name }),
        useDashboard: () => ({ dashboard: ref({ getConfig }) }),
    }
})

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

    describe('webhook call', () => {
        const script = 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8'

        function webhookEvent(data: Partial<HttpEventData> = {}): ServiceEvent {
            return {
                id: 'w1',
                traits: { namespace: 'http', name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' },
                time: '2023-02-14T11:01:00.000000+01:00',
                data: {
                    request: { method: 'POST', url: 'http://127.0.0.1:18081/pets' },
                    response: { statusCode: 200, headers: {}, size: 17 },
                    duration: 27,
                    script,
                    ...data,
                },
            } as unknown as ServiceEvent
        }

        beforeEach(() => {
            getConfig.mockReset()
            getConfig.mockReturnValue({ config: ref({ id: script, url: 'file:///mocks/script.js' }), close: vi.fn() })
        })

        it('links the webhook instead of path and API', () => {
            const card = mountCard(webhookEvent()).element

            const link = field(card, 'Webhook')!
            expect(text(link)).toBe('POST newPet')
            expect(JSON.parse(link.getAttribute('href')!)).toEqual({
                name: 'httpWebhook',
                params: { service: 'Swagger Petstore', webhook: 'newPet', method: 'post' },
            })
            expect(field(card, 'Operation')).toBeUndefined()
            expect(field(card, 'API')).toBeUndefined()
            expect(field(card, 'Error')).toBeUndefined()
        })

        it('links the script config by its file name', () => {
            const card = mountCard(webhookEvent()).element

            const link = field(card, 'Script')!
            expect(text(link)).toBe('script.js')
            expect(JSON.parse(link.getAttribute('href')!)).toEqual({ name: 'config', params: { id: script } })
            expect(getConfig).toHaveBeenCalledWith(script)
        })

        it('has no Client IP', () => {
            const card = mountCard(webhookEvent()).element

            expect(hasElementWithText(card, 'Client IP')).toBe(false)
        })

        it('leaves the error text out for validation errors, which the view shows as a table', () => {
            const card = mountCard(webhookEvent({
                error: 'validating response failed: 1 validation error:',
                validationErrors: [{ location: 'response.body', path: '', keyword: 'type', message: 'wrong' }],
            })).element

            expect(field(card, 'Error')).toBeUndefined()
        })

        it('shows the error of a call that got no response as failed', () => {
            const card = mountCard(webhookEvent({ response: undefined, error: 'connection refused' })).element

            expect(text(field(card, 'Status'))).toBe('failed')
            expect(text(field(card, 'Error'))).toBe('connection refused')
            expect(hasElementWithText(card, 'Size')).toBe(false)
        })

        it('shows the error next to the response of a call that did not match the spec', () => {
            const card = mountCard(webhookEvent({ error: 'status 500 is not defined' })).element

            expect(text(field(card, 'Status'))).toContain('200')
            expect(text(field(card, 'Error'))).toBe('status 500 is not defined')
        })
    })

    it('shows no Script and no Error for an incoming request', () => {
        const card = mountCard(petstoreEvent()).element

        expect(field(card, 'Script')).toBeUndefined()
        expect(field(card, 'Error')).toBeUndefined()
        expect(text(field(card, 'Client IP'))).toBe('10.0.0.5')
    })

    it('shows open instead of a duration while the feed is open', () => {
        const event = petstoreEvent()
        Object.assign(event.data, { duration: 0, open: true })

        expect(text(field(mountCard(event).element, 'Duration')!)).toBe('open')
    })

    it('shows the duration of a finished request', () => {
        expect(text(field(mountCard(petstoreEvent()).element, 'Duration')!)).toBe('12 [ms]')
    })

    describe('Override', () => {
        const overridden = (override: HttpEventOverride) => {
            const event = petstoreEvent()
            Object.assign(event.data, { override })
            return mountCard(event).element
        }

        it('shows the status and the delay of the override', () => {
            expect(text(field(overridden({ statusCode: 503, delay: 2000 }), 'Override'))).toBe('503 after 2000 ms')
        })

        it('says that the override was not applied when a handler started a stream', () => {
            expect(text(field(overridden({ statusCode: 503, skipped: 'stream' }), 'Override'))).toBe('not applied: a handler started a stream')
        })

        it('has no Override field for a request no override touched', () => {
            expect(field(mountCard(petstoreEvent()).element, 'Override')).toBeUndefined()
        })
    })
})
