import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'

const event = ref<unknown>(null)
const eventLoading = ref(true)
const error = ref<string | null>(null)
const notFound = ref(false)
const refreshEvent = vi.fn()
const mail = ref<unknown>(null)
const mailLoading = ref(true)
const mailError = ref<string | null>(null)
const mailNotFound = ref(false)
const refreshMail = vi.fn()
const closeMail = vi.fn()
const getEvent = vi.fn()
const getMail = vi.fn()

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getEvent, getMail }) }),
}))

import { useMailEvent } from './use-mail-event'

function recorded(data: object = {}) {
    return {
        id: 'e1',
        traits: { namespace: 'mail', name: 'Mail Testserver' },
        data: { from: 'alice@mokapi.io', to: ['bob@mokapi.io'], messageId: 'm1', subject: 'Hi', duration: 3, error: '', actions: null, ...data },
    }
}

function mountUseMailEvent(id: Ref<string>) {
    let result!: ReturnType<typeof useMailEvent>
    mount(defineComponent({
        setup() {
            result = useMailEvent(() => id.value)
            return () => null
        },
    }))
    return result
}

async function eventArrives(e: object) {
    event.value = e
    eventLoading.value = false
    await nextTick()
}

describe('useMailEvent', () => {
    beforeEach(() => {
        event.value = null
        error.value = null
        notFound.value = false
        eventLoading.value = true
        mail.value = null
        mailLoading.value = true
        mailError.value = null
        mailNotFound.value = false
        vi.clearAllMocks()
        getEvent.mockImplementation(() => ({ event, isLoading: eventLoading, error, notFound, refresh: refreshEvent, close: vi.fn() }))
        getMail.mockImplementation(() => ({ mail, isLoading: mailLoading, error: mailError, notFound: mailNotFound, refresh: refreshMail, close: closeMail }))
    })

    it('has no content state and fetches no mail until the event arrives', () => {
        const result = mountUseMailEvent(ref('e1'))

        expect(getEvent).toHaveBeenCalledWith('e1')
        expect(getMail).not.toHaveBeenCalled()
        expect(result.state.value).toEqual({ status: 'loading' })
        expect(result.contentState.value).toBeUndefined()
    })

    it('passes on the load state of the event and Try again', async () => {
        const result = mountUseMailEvent(ref('e1'))
        await eventArrives(recorded())

        error.value = 'Internal Server Error: boom'
        await nextTick()
        result.retry()

        expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
        expect(refreshEvent).toHaveBeenCalledOnce()
    })

    describe('content of an accepted mail', () => {
        it('loads the mail an accepted event names and is ready with it', async () => {
            const result = mountUseMailEvent(ref('e1'))

            await eventArrives(recorded())
            expect(result.contentState.value).toEqual({ status: 'loading' })
            mail.value = { service: 'Mail Testserver', data: { messageId: 'm1' } }
            mailLoading.value = false
            await nextTick()

            expect(getMail).toHaveBeenCalledWith('m1')
            expect(result.mail.value).toEqual(mail.value)
            expect(result.rejected.value).toBe(false)
            expect(result.contentState.value).toEqual({ status: 'ready' })
        })

        it('is not found when Mokapi no longer has the mail, the facts of the event stay', async () => {
            const result = mountUseMailEvent(ref('e1'))

            await eventArrives(recorded())
            mailNotFound.value = true
            mailLoading.value = false
            await nextTick()

            expect(result.mail.value).toBeNull()
            expect(result.contentState.value).toEqual({ status: 'notFound' })
            expect(result.data.value?.subject).toBe('Hi')
        })

        it('is failed with the reason when the mail could not be loaded, and the event is still ready', async () => {
            const result = mountUseMailEvent(ref('e1'))

            await eventArrives(recorded())
            mailError.value = 'Internal Server Error: boom'
            mailLoading.value = false
            await nextTick()

            expect(result.contentState.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
            expect(result.state.value).toEqual({ status: 'ready' })
            expect(result.data.value?.subject).toBe('Hi')
        })

        it('loads the mail again with retryContent, not the event', async () => {
            const result = mountUseMailEvent(ref('e1'))
            await eventArrives(recorded())
            mailError.value = 'Internal Server Error: boom'
            await nextTick()

            result.retryContent()

            expect(refreshMail).toHaveBeenCalledOnce()
            expect(refreshEvent).not.toHaveBeenCalled()
        })

        it('is not found for an accepted mail without a message id, nothing can be fetched', async () => {
            const result = mountUseMailEvent(ref('e1'))

            await eventArrives(recorded({ messageId: '' }))

            expect(getMail).not.toHaveBeenCalled()
            expect(result.contentState.value).toEqual({ status: 'notFound' })
        })
    })

    it('never fetches the mail of a rejected event and has no content state', async () => {
        const result = mountUseMailEvent(ref('e1'))

        await eventArrives(recorded({ messageId: 'm1', error: 'Mail rejected by rule spam' }))

        expect(getMail).not.toHaveBeenCalled()
        expect(result.rejected.value).toBe(true)
        expect(result.contentState.value).toBeUndefined()
    })

    it('has no mail and no content state for an unknown event id', async () => {
        const result = mountUseMailEvent(ref('unknown'))

        notFound.value = true
        eventLoading.value = false
        await nextTick()

        expect(result.event.value).toBeNull()
        expect(result.state.value).toEqual({ status: 'notFound' })
        expect(result.contentState.value).toBeUndefined()
    })

    it('loads again when the id changes', async () => {
        const id = ref('e1')
        mountUseMailEvent(id)
        await eventArrives(recorded())

        id.value = 'e2'
        await nextTick()

        expect(getEvent).toHaveBeenLastCalledWith('e2')
    })

    it('fetches the mail of the next event and closes the request of the previous one', async () => {
        const result = mountUseMailEvent(ref('e1'))
        await eventArrives(recorded({ messageId: 'm1' }))
        expect(getMail).toHaveBeenLastCalledWith('m1')

        await eventArrives(recorded({ messageId: 'm2' }))

        expect(getMail).toHaveBeenLastCalledWith('m2')
        expect(closeMail).toHaveBeenCalled()
        expect(result.data.value?.messageId).toBe('m2')
    })
})
