import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { noticesOf, type NoticeInput } from '@/composables/playground-notices'
import ScriptNotices from './ScriptNotices.vue'

const mounted: VueWrapper[] = []

function mountNotices(input: Partial<NoticeInput>) {
    const wrapper = mount(ScriptNotices, { props: { notices: noticesOf({ mode: 'ready', changed: false, ...input }) } })
    mounted.push(wrapper)
    return wrapper
}

const button = (view: VueWrapper, name: string) => view.findAll('button').find(b => b.text() === name)
const roles = (view: VueWrapper) => view.findAll('[role]').map(n => n.attributes('role'))

describe('ScriptNotices', () => {
    beforeEach(() => {
        vi.useFakeTimers()
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
        vi.useRealTimers()
        delete (navigator as { clipboard?: unknown }).clipboard
    })

    it('shows nothing for a script that runs as it is', () => {
        expect(mountNotices({}).text()).toBe('')
    })

    describe('script failed', () => {
        const error = { message: 'unexpected "="', line: 2, column: 7 }

        it('is an alert with the title, the line and the reason, and a button to the line', async () => {
            const view = mountNotices({ error })

            expect(roles(view)).toEqual(['alert'])
            expect(view.get('.script-notice-title').text()).toBe('Script failed')
            expect(view.text()).toContain('Line 2: unexpected "="')

            await button(view, 'Go to line 2')!.trigger('click')

            expect(view.emitted('goToLine')).toEqual([[2]])
        })

        it('has no button for an error without a line', () => {
            const view = mountNotices({ error: { message: 'no default export' } })

            expect(view.text()).toContain('no default export')
            expect(view.text()).not.toContain('Line')
            expect(view.findAll('button')).toHaveLength(0)
        })
    })

    describe('changed after the run', () => {
        it('is a status with a button that discards the changes', async () => {
            const view = mountNotices({ changed: true })

            expect(roles(view)).toEqual(['status'])
            expect(view.text()).toContain('You changed the script.')

            await button(view, 'Discard changes')!.trigger('click')

            expect(view.emitted('discard')).toHaveLength(1)
        })
    })

    describe('run rejected or failed', () => {
        it('is an alert with the reason and a Dismiss button', async () => {
            const view = mountNotices({ rejection: 'Mokapi did not accept the script: the source is larger than 1 MB.' })

            expect(roles(view)).toEqual(['alert'])
            expect(view.text()).toContain('the source is larger than 1 MB')

            await button(view, 'Dismiss')!.trigger('click')

            expect(view.emitted('dismiss')).toHaveLength(1)
        })
    })

    describe('option is off', () => {
        it('says how to turn it on, with the command, and links the security note', () => {
            const view = mountNotices({ mode: 'off' })

            expect(roles(view)).toEqual(['note'])
            expect(view.text()).toContain('Running scripts is turned off. Restart Mokapi with')
            expect(view.get('code').text()).toBe('mokapi --api-playground')
            expect(view.get('a').attributes('href')).toBe('/docs/configuration/local-setup#script-playground')
            expect(view.get('a').text()).toBe('Security note')
        })

        it('copies the command and says so for a moment', async () => {
            const writeText = vi.fn().mockResolvedValue(undefined)
            Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
            const view = mountNotices({ mode: 'off' })

            await button(view, 'Copy')!.trigger('click')

            expect(writeText).toHaveBeenCalledWith('mokapi --api-playground')
            expect(button(view, 'Copied')).toBeDefined()
            await vi.advanceTimersByTimeAsync(1500)
            expect(button(view, 'Copy')).toBeDefined()
        })
    })

    describe('demo', () => {
        it('says what is possible, without a button', () => {
            const view = mountNotices({ mode: 'demo' })

            expect(roles(view)).toEqual(['note'])
            expect(view.text()).toBe("Scripts can't run in the demo. You can edit and download them.")
            expect(view.findAll('button')).toHaveLength(0)
        })
    })

    it('shows several at once, one under the other', () => {
        const view = mountNotices({ mode: 'off', rejection: 'forbidden', error: { message: 'boom', line: 1 } })

        expect(roles(view)).toEqual(['alert', 'alert', 'note'])
    })
})
