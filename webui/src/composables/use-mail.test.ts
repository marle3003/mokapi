import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'

const mail = ref<unknown>(null)
const isLoading = ref(true)
const error = ref<string | null>(null)
const notFound = ref(false)
const refreshMail = vi.fn()
const closeMail = vi.fn()
const getMail = vi.fn()

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getMail }) }),
}))

import { useMail } from './use-mail'

const received = { service: 'Mail Testserver', data: { messageId: 'm1' } }

function mountUseMail(id: Ref<string | undefined>) {
    let result!: ReturnType<typeof useMail>
    const wrapper = mount(defineComponent({
        setup() {
            result = useMail(() => id.value)
            return () => null
        },
    }))
    return { result, wrapper }
}

describe('useMail', () => {
    beforeEach(() => {
        mail.value = null
        isLoading.value = true
        error.value = null
        notFound.value = false
        vi.clearAllMocks()
        getMail.mockImplementation(() => ({ mail, isLoading, error, notFound, refresh: refreshMail, close: closeMail }))
    })

    it('loads the mail by its message id and is loading until it arrives', () => {
        const { result } = mountUseMail(ref('m1'))

        expect(getMail).toHaveBeenCalledWith('m1')
        expect(result.state.value).toEqual({ status: 'loading' })
        expect(result.mail.value).toBeNull()
    })

    it('is ready once the mail is there', async () => {
        const { result } = mountUseMail(ref('m1'))

        mail.value = received
        isLoading.value = false
        await nextTick()

        expect(result.state.value).toEqual({ status: 'ready' })
        expect(result.mail.value).toEqual(received)
    })

    it('is not found once Mokapi says there is no such mail', async () => {
        const { result } = mountUseMail(ref('m1'))

        notFound.value = true
        isLoading.value = false
        await nextTick()

        expect(result.state.value).toEqual({ status: 'notFound' })
    })

    it('is failed with the reason, and loads again with retry', async () => {
        const { result } = mountUseMail(ref('m1'))

        error.value = 'Internal Server Error: boom'
        isLoading.value = false
        await nextTick()
        result.retry()

        expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
        expect(refreshMail).toHaveBeenCalledOnce()
    })

    it('stays failed while retry loads, so the view does not flicker to loading', async () => {
        const { result } = mountUseMail(ref('m1'))
        error.value = 'Internal Server Error: boom'
        isLoading.value = false
        await nextTick()

        result.retry()
        isLoading.value = true
        await nextTick()

        expect(result.state.value.status).toBe('failed')
    })

    it('asks for the next mail when the id changes, as the link In-Reply-To does', async () => {
        const id = ref<string | undefined>('m1')
        mountUseMail(id)

        id.value = 'm2'
        await nextTick()

        expect(getMail).toHaveBeenLastCalledWith('m2')
    })

    it('never shows the mail of the previous id for another one', async () => {
        const id = ref<string | undefined>('m1')
        const { result } = mountUseMail(id)
        mail.value = received
        isLoading.value = false
        await nextTick()
        getMail.mockImplementationOnce(() => ({
            mail: ref(null), isLoading: ref(true), error: ref(null), notFound: ref(false), refresh: refreshMail, close: closeMail,
        }))

        id.value = 'm2'
        await nextTick()

        expect(result.mail.value).toBeNull()
        expect(result.state.value).toEqual({ status: 'loading' })
    })

    it('asks for nothing without a message id', () => {
        const { result } = mountUseMail(ref(undefined))

        expect(getMail).not.toHaveBeenCalled()
        expect(result.mail.value).toBeNull()
        expect(result.state.value).toEqual({ status: 'loading' })
    })

    it('closes the request when the id changes and when the view is removed', async () => {
        const id = ref<string | undefined>('m1')
        const { wrapper } = mountUseMail(id)

        id.value = 'm2'
        await nextTick()
        expect(closeMail).toHaveBeenCalledOnce()

        wrapper.unmount()
        expect(closeMail).toHaveBeenCalledTimes(2)
    })
})
