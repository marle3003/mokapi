import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'

const route = reactive<{ meta: Record<string, string> }>({ meta: { mode: 'live' } })
const getBrunoCollectionUrl = vi.fn()

vi.mock('@/router', () => ({
    useRoute: () => route,
}))
vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getBrunoCollectionUrl }) }),
}))
vi.mock('bootstrap', () => ({
    Modal: class {
        show() {}
        hide() {}
    },
}))

import Bruno from './Bruno.vue'

function mountDialog(type: 'http' | 'websocket', serviceName = 'My Service') {
    return mount(Bruno, { props: { type, serviceName, visible: false } })
}

beforeEach(() => {
    route.meta = { mode: 'live' }
    getBrunoCollectionUrl.mockReset()
    getBrunoCollectionUrl.mockImplementation((type: string, name: string, params: URLSearchParams) =>
        ref(`/api/services/${type}/${encodeURIComponent(name)}/bruno.yaml?${params}`))
})

describe('Bruno export dialog options', () => {
    it('shows folder arrangement and item name for http', () => {
        const wrapper = mountDialog('http')

        expect(wrapper.find('#bruno-base-url').exists()).toBe(true)
        expect(wrapper.find('#bruno-folder-arrangment').exists()).toBe(true)
        expect(wrapper.find('#bruno-item-name').exists()).toBe(true)
    })

    it('shows only the base url for websocket', () => {
        const wrapper = mountDialog('websocket')

        expect(wrapper.find('#bruno-base-url').exists()).toBe(true)
        expect(wrapper.find('#bruno-folder-arrangment').exists()).toBe(false)
        expect(wrapper.find('#bruno-item-name').exists()).toBe(false)
    })
})

describe('Bruno export dialog download url', () => {
    it('sends the base url as baseUrl for http', () => {
        const wrapper = mountDialog('http')

        const [type, name, params] = getBrunoCollectionUrl.mock.lastCall!
        expect(type).toBe('http')
        expect(name).toBe('My Service')
        expect(params.get('baseUrl')).toBe(window.location.host)
        expect(params.has('host')).toBe(false)
        expect(params.get('folderArrangement')).toBe('tags')
        expect(params.get('itemName')).toBe('summary')
        expect((wrapper.find('#bruno-download-url').element as HTMLInputElement).value)
            .toContain('/api/services/http/My%20Service/bruno.yaml?baseUrl=')
    })

    it('sends only baseUrl for websocket', () => {
        mountDialog('websocket')

        const [type, , params] = getBrunoCollectionUrl.mock.lastCall!
        expect(type).toBe('websocket')
        expect([...params.keys()]).toEqual(['baseUrl'])
    })

    it('uses a changed base url', async () => {
        const wrapper = mountDialog('websocket')

        await wrapper.find('#bruno-base-url').setValue('example.org:9000')

        const params = getBrunoCollectionUrl.mock.lastCall![2]
        expect(params.get('baseUrl')).toBe('example.org:9000')
        expect((wrapper.find('#bruno-download-url').element as HTMLInputElement).value)
            .toBe('/api/services/websocket/My%20Service/bruno.yaml?baseUrl=example.org%3A9000')
    })
})

describe('Bruno export dialog in demo mode', () => {
    beforeEach(() => {
        route.meta = { mode: 'demo' }
    })

    it.each([
        ['http', '/demo/bruno.yaml'],
        ['websocket', '/demo/bruno-websocket.yaml'],
    ] as const)('downloads the static file for %s', (type, file) => {
        const wrapper = mountDialog(type)

        expect((wrapper.find('#bruno-download-url').element as HTMLInputElement).value).toBe(file)
        expect(wrapper.find('a[download]').attributes('href')).toBe(file)
    })

    it('disables the inputs', () => {
        const wrapper = mountDialog('http')

        expect(wrapper.find('#bruno-base-url').attributes('disabled')).toBeDefined()
        expect(wrapper.find('#bruno-folder-arrangment').attributes('disabled')).toBeDefined()
        expect(wrapper.find('#bruno-item-name').attributes('disabled')).toBeDefined()
    })
})
