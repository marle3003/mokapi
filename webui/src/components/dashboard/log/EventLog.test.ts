import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h, nextTick, reactive, ref } from 'vue'
import { panelSlotId, panelSlotKey } from '@/composables/panel-slot'
import type { LogState } from '@/composables/use-filtered-log'
import EventLog from './EventLog.vue'

// what the composable of a log gives, with a filter only if the log offers "Only failed"
function logModel(options: { state?: LogState, onlyFailed?: boolean, total?: number } = {}) {
    return {
        state: ref<LogState>(options.state ?? 'list'),
        loadFailure: ref<string | null>(null),
        retry: vi.fn(),
        failedCount: ref<number>(),
        paging: reactive({ current: 1, size: 25 }),
        result: ref<ServiceEventPage | null>({ items: [], total: options.total ?? 1 } as unknown as ServiceEventPage),
        events: ref([{ id: 'a' }] as unknown as ServiceEvent[]),
        paused: ref(false),
        canPause: ref(true),
        togglePause: vi.fn(),
        selectedId: ref<string>(),
        ...((options.onlyFailed ?? true) && { filter: reactive({ failed: false }), clearFilter: vi.fn() }),
    }
}

function mountLog(log = logModel(), noun: 'request' | 'message' = 'message') {
    return mount(EventLog, {
        props: { log, noun, title: 'Recent Messages' },
        slots: {
            filters: () => h('span', { class: 'the-filters' }),
            empty: () => h('p', 'A message shows up here.'),
            table: ({ headingId }: { headingId: string }) => h('table', { 'aria-labelledby': headingId }),
            panel: () => h('aside', 'the panel'),
        },
    })
}

const button = (wrapper: ReturnType<typeof mountLog>, name: string) =>
    wrapper.findAll('button').find(b => b.text().replace(/\s+/g, ' ').trim() === name)

describe('EventLog', () => {
    it('shows toolbar, table, paging and panel, with a hidden heading as name', () => {
        const wrapper = mountLog(logModel({ total: 30 }))

        const heading = wrapper.get('h2')
        expect(heading.text()).toBe('Recent Messages')
        expect(heading.classes()).toContain('visually-hidden')
        expect(wrapper.get('section.log-list').attributes('aria-labelledby')).toBe(heading.attributes('id'))
        expect(wrapper.get('table').attributes('aria-labelledby')).toBe(heading.attributes('id'))
        expect(wrapper.find('.log-toolbar .the-filters').exists()).toBe(true)
        expect(wrapper.text()).toContain('of 30 messages')
        expect(wrapper.find('aside').exists()).toBe(true)
    })

    it('lies flat on the background: the list is no card', () => {
        const wrapper = mountLog(logModel({ total: 30 }))

        expect(wrapper.find('.card').exists()).toBe(false)
        expect(wrapper.find('.card-body').exists()).toBe(false)
    })

    it('shows the heading above the log where two logs share a view, with what explains the log', () => {
        const wrapper = mount(EventLog, {
            props: { log: logModel(), noun: 'request', title: 'Requests', heading: true },
            slots: { description: () => 'This view shows some requests', table: () => h('table') },
        })

        const heading = wrapper.get('h2')
        expect(heading.classes()).not.toContain('visually-hidden')
        expect(wrapper.get('section.log-list').attributes('aria-labelledby')).toBe(heading.attributes('id'))
        expect(wrapper.find('section.log-list h2').exists()).toBe(false)
        expect(wrapper.get('.log-description').text()).toBe('This view shows some requests')
    })

    it('gives two logs of one view their own names', () => {
        const wrapper = mount({
            render: () => h('div', [1, 2].map(n => h(EventLog, { log: logModel(), noun: 'message', title: `Log ${n}` }))),
        })

        const ids = wrapper.findAll('h2').map(x => x.attributes('id'))
        expect(new Set(ids).size).toBe(2)
    })

    it('marks an open panel, so that the stylesheet can make room for it', async () => {
        const log = logModel()
        const wrapper = mountLog(log)
        expect(wrapper.find('.has-panel').exists()).toBe(false)

        log.selectedId.value = 'a'
        await nextTick()

        expect(wrapper.classes()).toContain('has-panel')
        expect(wrapper.get('.log-layout').classes()).toContain('has-panel')
    })

    describe('panel slot', () => {
        let slot: HTMLElement | undefined
        afterEach(() => slot?.remove())

        // a log whose panel is in the slot of the layout, with a panel that shows its selected row
        function mountDocked(log = logModel()) {
            slot = document.createElement('div')
            slot.id = panelSlotId
            document.body.append(slot)
            const wrapper = mount(EventLog, {
                props: { log, noun: 'message', title: 'Recent Messages' },
                slots: { panel: () => log.selectedId.value ? h('aside', `panel of ${log.selectedId.value}`) : null },
                global: { provide: { [panelSlotKey as symbol]: `#${panelSlotId}` } },
            })
            return wrapper
        }

        it('shows the panel in the slot of the layout, not in the log', async () => {
            const log = logModel()
            const wrapper = mountDocked(log)
            await nextTick()
            expect(slot!.querySelector('aside')).toBeNull()

            log.selectedId.value = 'a'
            await nextTick()

            expect(slot!.querySelector('aside')?.textContent).toBe('panel of a')
            expect(wrapper.find('aside').exists()).toBe(false)
            expect(wrapper.get('.log-layout').classes()).toContain('has-panel')
        })

        it('shows a panel that is open from the start in the slot', async () => {
            const log = logModel()
            log.selectedId.value = 'a'

            mountDocked(log)
            await nextTick()

            expect(slot!.querySelectorAll('aside')).toHaveLength(1)
        })

        it('leaves nothing in the slot when the log goes', async () => {
            const log = logModel()
            log.selectedId.value = 'a'
            const wrapper = mountDocked(log)
            await nextTick()

            wrapper.unmount()

            expect(slot!.querySelector('aside')).toBeNull()
        })

        it('holds the panel of one log at a time where two logs share a view', async () => {
            const [first, second] = [logModel(), logModel()]
            slot = document.createElement('div')
            slot.id = panelSlotId
            document.body.append(slot)
            mount({
                render: () => h('div', [first, second].map((log, n) => h(EventLog, { log, noun: 'message', title: `Log ${n}` },
                    { panel: () => log.selectedId.value ? h('aside', `panel of log ${n}`) : null }))),
            }, { global: { provide: { [panelSlotKey as symbol]: `#${panelSlotId}` } } })

            first.selectedId.value = 'a'
            await nextTick()
            expect([...slot.querySelectorAll('aside')].map(a => a.textContent)).toEqual(['panel of log 0'])

            // a selection in the other log takes the view over
            first.selectedId.value = undefined
            second.selectedId.value = 'b'
            await nextTick()

            expect([...slot.querySelectorAll('aside')].map(a => a.textContent)).toEqual(['panel of log 1'])
        })
    })

    describe('Only failed', () => {
        it('shows the number of failed entries and switches the filter', async () => {
            const log = logModel()
            log.failedCount.value = 2
            const wrapper = mountLog(log)

            const onlyFailed = button(wrapper, 'Only failed 2')!
            expect(onlyFailed.attributes('aria-pressed')).toBe('false')
            expect(onlyFailed.get('b').classes()).toContain('has-failed')

            await onlyFailed.trigger('click')

            expect(log.filter!.failed).toBe(true)
            expect(onlyFailed.attributes('aria-pressed')).toBe('true')
        })

        it('has no number before it is known', () => {
            expect(button(mountLog(), 'Only failed')).toBeDefined()
        })

        it('is left out of a log without it', () => {
            expect(button(mountLog(logModel({ onlyFailed: false })), 'Only failed')).toBeUndefined()
        })
    })

    it('pauses with the button, if the log can be paused', async () => {
        const log = logModel()
        const wrapper = mountLog(log)

        await button(wrapper, 'Pause')!.trigger('click')
        expect(log.togglePause).toHaveBeenCalledOnce()

        log.canPause.value = false
        await nextTick()
        expect(button(wrapper, 'Pause')).toBeUndefined()
    })

    describe('states', () => {
        it('says that the entries are loading', () => {
            const wrapper = mountLog(logModel({ state: 'loading' }), 'request')

            expect(wrapper.get('[role="status"]').text()).toBe('Loading requests...')
            expect(wrapper.find('table').exists()).toBe(false)
        })

        it('says why they could not be loaded and tries again', async () => {
            const log = logModel({ state: 'failed' })
            log.loadFailure.value = 'boom'
            const wrapper = mountLog(log)

            const alert = wrapper.get('[role="alert"]')
            expect(alert.get('h3').text()).toBe('Messages could not be loaded')
            expect(alert.get('p').text()).toBe('boom')

            await button(wrapper, 'Try again')!.trigger('click')
            expect(log.retry).toHaveBeenCalledOnce()
        })

        it('says what fills an empty log', () => {
            const wrapper = mountLog(logModel({ state: 'empty' }))

            expect(wrapper.get('h3').text()).toBe('No messages yet')
            expect(wrapper.text()).toContain('A message shows up here.')
            expect(wrapper.find('table').exists()).toBe(false)
        })

        it('offers all entries if nothing failed', async () => {
            const log = logModel({ state: 'nothing-failed' })
            log.filter!.failed = true
            const wrapper = mountLog(log)

            expect(wrapper.get('h3').text()).toBe('Nothing failed')
            await button(wrapper, 'Show all messages')!.trigger('click')

            expect(log.filter!.failed).toBe(false)
        })

        it('offers to clear a filter without a match', async () => {
            const log = logModel({ state: 'no-match' })
            const wrapper = mountLog(log)

            expect(wrapper.get('h3').text()).toBe('No message matches the filter')
            await button(wrapper, 'Clear filter')!.trigger('click')

            expect(log.clearFilter).toHaveBeenCalledOnce()
        })
    })
})
