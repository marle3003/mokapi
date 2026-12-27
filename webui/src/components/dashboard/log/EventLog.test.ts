import { mount, RouterLinkStub } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, reactive, ref, type Component } from 'vue'
import { provideLogRole, type LogRole } from '@/composables/log-role'
import { detailPanelSlotId, panelSlotId, panelSlotKey } from '@/composables/panel-slot'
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
    it('shows toolbar, table, paging and, while a row is selected, the panel, with a hidden heading as name', () => {
        const log = logModel({ total: 30 })
        log.selectedId.value = 'a'
        const wrapper = mountLog(log)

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

    it('has no toolbar when there is nothing to put in it: it would leave a gap above the chip', () => {
        const log = logModel({ onlyFailed: false })
        log.canPause.value = false
        const wrapper = mount(EventLog, {
            props: { log, noun: 'call', title: 'Webhook Calls', entry: 'Webhook: POST newPet' },
            slots: { table: () => h('table') },
        })

        expect(wrapper.find('.log-toolbar').exists()).toBe(false)
        expect(wrapper.get('.entry-chip').text()).toBe('Webhook: POST newPet')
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

        it('says Nothing failed in its own words only with a title for a filter without a match, and Clear filter switches Only failed off', async () => {
            const log = logModel({ state: 'nothing-failed' })
            log.filter!.failed = true
            const wrapper = mount(EventLog, {
                props: { log, noun: 'run', title: 'Recent Jobs', noMatchTitle: 'Nothing matches the filter' },
                slots: { empty: () => h('p'), table: () => h('table') },
            })

            expect(wrapper.get('h3').text()).toBe('Nothing matches the filter')
            expect(button(wrapper as ReturnType<typeof mountLog>, 'Show all runs')).toBeUndefined()
            await button(wrapper as ReturnType<typeof mountLog>, 'Clear filter')!.trigger('click')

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

    // the log below a component with a role, as the frame of a service has it
    function mountWithRole(role: LogRole | undefined, props: Record<string, unknown> = {}, log = logModel()) {
        const scope = defineComponent({
            setup() {
                provideLogRole(role)
                return () => h(EventLog as Component, { log, noun: 'request', title: 'Recent Requests', ...props }, {
                    filters: () => h('span', { class: 'the-filters' }),
                    empty: () => h('p', 'A request shows up here.'),
                    table: () => h('table'),
                    panel: () => log.selectedId.value ? h('aside', `panel of ${log.selectedId.value}`) : null,
                })
            },
        })
        return { wrapper: mount(scope, { global: { stubs: { RouterLink: RouterLinkStub } } }), log }
    }

    describe('texts of a log of other entries', () => {
        const mountChains = (log: ReturnType<typeof logModel>, extra: Record<string, unknown> = {}, slots: Record<string, unknown> = {}) => mount(EventLog, {
            props: { log, noun: 'chain', title: 'Timeline', subject: 'Timeline', emptyTitle: 'No events yet', ...extra },
            slots: { empty: () => h('p', 'Events show up here.'), table: () => h('table'), ...slots },
        })

        it('names its subject where the entries are not what failed to load', () => {
            const wrapper = mountChains(logModel({ state: 'failed' }))

            expect(wrapper.get('[role="alert"]').text()).toContain('Timeline could not be loaded')
        })

        it('says what is missing in the words of its entries', async () => {
            const wrapper = mountChains(logModel({ state: 'loading' }))
            expect(wrapper.get('[role="status"]').text()).toBe('Loading chains...')

            const nothingFailed = mountChains(logModel({ state: 'nothing-failed' }))
            expect(nothingFailed.text()).toContain('Show all chains')

            const noMatch = mountChains(logModel({ state: 'no-match' }))
            expect(noMatch.text()).toContain('No chain matches the filter')
        })

        it('has its own title for an empty log', () => {
            const wrapper = mountChains(logModel({ state: 'empty' }))

            expect(wrapper.text()).toContain('No events yet')
            expect(wrapper.text()).toContain('Events show up here.')
        })

        it('has its own title for a filter without a match, and still offers to clear it', async () => {
            const log = logModel({ state: 'no-match' })
            const wrapper = mountChains(log, { noMatchTitle: 'Nothing matches the filter' })

            expect(wrapper.get('h3').text()).toBe('Nothing matches the filter')
            await button(wrapper as ReturnType<typeof mountLog>, 'Clear filter')!.trigger('click')
            expect(log.clearFilter).toHaveBeenCalledOnce()
        })

        it('keeps the title of the noun without that text', () => {
            expect(mountChains(logModel({ state: 'no-match' })).get('h3').text()).toBe('No chain matches the filter')
        })

        it('counts its entries in the paging', () => {
            expect(mountChains(logModel({ total: 30 })).text()).toContain('of 30 chains')
        })

        it('shows a notice above the rows and not instead of them, outside the area that scrolls', () => {
            const wrapper = mountChains(logModel(), {}, { notice: () => h('p', { class: 'the-notice' }, 'Reload failed') })

            const html = wrapper.html()
            expect(html.indexOf('the-notice')).toBeGreaterThan(-1)
            expect(html.indexOf('the-notice')).toBeLessThan(html.indexOf('<table'))
            expect(wrapper.find('.log-layout .the-notice').exists()).toBe(false)
        })

        it('shows no notice where the log is loading, failed or empty', () => {
            const notice = { notice: () => h('p', { class: 'the-notice' }, 'x') }
            for (const state of ['loading', 'failed', 'empty', 'no-match'] as const) {
                expect(mountChains(logModel({ state }), {}, notice).find('.the-notice').exists()).toBe(false)
            }
        })

        it('has no place for a panel without a panel slot', async () => {
            const slot = document.createElement('div')
            slot.id = panelSlotId
            document.body.append(slot)
            const log = logModel()
            log.selectedId.value = 'a'
            const wrapper = mount(EventLog, {
                props: { log, noun: 'chain', title: 'Timeline' },
                slots: { table: () => h('table') },
                global: { provide: { [panelSlotKey as symbol]: `#${panelSlotId}` } },
            })
            await nextTick()

            expect(slot.children).toHaveLength(0)
            expect(wrapper.find('.dashboard-panel-slot').exists()).toBe(false)
            slot.remove()
        })

        it('keeps the texts of the other logs without them', () => {
            const failed = mountLog(logModel({ state: 'failed' }))
            expect(failed.get('[role="alert"]').text()).toContain('Messages could not be loaded')

            const empty = mountLog(logModel({ state: 'empty' }))
            expect(empty.text()).toContain('No messages yet')
        })
    })

    describe('chip of the entry', () => {
        const entry = 'Path: POST /pet'

        it('names the entry that the log is filtered by, with a button that removes it', async () => {
            const { wrapper } = mountWithRole('owner', { entry })

            expect(wrapper.get('.entry-chip').text()).toBe(entry)
            await wrapper.get('button[aria-label="Remove Path: POST /pet"]').trigger('click')

            expect(wrapper.findComponent(EventLog).emitted('removeEntry')).toHaveLength(1)
        })

        it('is not one of the filters: they have their own list', () => {
            const { wrapper } = mountWithRole('owner', { entry })

            expect(wrapper.find('ul[aria-label="Active filters"]').exists()).toBe(false)
            expect(wrapper.find('.entry-chip').element.closest('.log-filters')).toBeNull()
        })

        it('stands in a log without other filters, like the calls of a webhook', () => {
            const log = logModel({ onlyFailed: false })
            const wrapper = mount(EventLog, {
                props: { log, noun: 'call', title: 'Recent Webhook Calls', entry: 'Webhook: POST newPet' },
                slots: { table: () => h('table') },
            })

            expect(wrapper.get('.entry-chip').text()).toBe('Webhook: POST newPet')
            expect(wrapper.find('.log-filters').exists()).toBe(false)
        })

        it('keeps a long name inside of the log, the full text is in its tooltip', () => {
            const long = `Path: GET /${'segment/'.repeat(40)}`
            const { wrapper } = mountWithRole('owner', { entry: long })

            expect(wrapper.get('.entry-chip-label').attributes('title')).toBe(long)
        })

        it('is not shown without an entry', () => {
            const { wrapper } = mountWithRole('owner')

            expect(wrapper.find('.entry-chip').exists()).toBe(false)
        })

        it.each(['empty', 'no-match', 'nothing-failed', 'loading'] as const)('stays while the log is %s', (state) => {
            const { wrapper } = mountWithRole('owner', { entry }, logModel({ state }))

            expect(wrapper.get('.entry-chip').text()).toBe(entry)
        })

        it('is not removed by Clear filter, which clears the filters only', async () => {
            const { wrapper, log } = mountWithRole('owner', { entry }, logModel({ state: 'no-match' }))

            await button(wrapper as never, 'Clear filter')!.trigger('click')

            expect(log.clearFilter).toHaveBeenCalledOnce()
            expect(wrapper.findComponent(EventLog).emitted('removeEntry')).toBeUndefined()
            expect(wrapper.find('.entry-chip').exists()).toBe(true)
        })
    })

    describe('Open as tab', () => {
        it('is an icon with a tooltip and an accessible name beside Pause', () => {
            const { wrapper } = mountWithRole(undefined, { openAsTab: { name: 'httpServiceLog' } })

            const link = wrapper.getComponent(RouterLinkStub)
            expect(link.props('to')).toEqual({ name: 'httpServiceLog' })
            expect(link.attributes('aria-label')).toBe('Open as tab')
            expect(link.attributes('title')).toBe('Open as tab')
            expect(link.text()).toBe('')
            expect(link.element.nextElementSibling?.textContent?.trim()).toBe('Pause')
        })

        it('is left out of a log that has no tab of its own', () => {
            expect(mountWithRole(undefined).wrapper.findComponent(RouterLinkStub).exists()).toBe(false)
        })

        it('stays when the log cannot be paused', async () => {
            const { wrapper, log } = mountWithRole(undefined, { openAsTab: { name: 'httpServiceLog' } })

            log.canPause.value = false
            await nextTick()

            expect(wrapper.findComponent(RouterLinkStub).exists()).toBe(true)
        })
    })

    describe('roles in the frame of a service', () => {
        let detail: HTMLElement | undefined
        afterEach(() => detail?.remove())

        function placeOfDetail() {
            detail = document.createElement('div')
            detail.id = detailPanelSlotId
            document.body.append(detail)
            return detail
        }

        it('does not mark the log on the left while its panel is open on the right: the rows keep their place', async () => {
            const place = placeOfDetail()
            const { wrapper, log } = mountWithRole('owner')

            log.selectedId.value = 'a'
            await nextTick()
            await nextTick()

            expect(wrapper.find('.has-panel').exists()).toBe(false)
            expect(place.querySelector('aside')?.textContent).toBe('panel of a')
        })

        it('marks a log that has the panel beside it, as before', async () => {
            const { wrapper, log } = mountWithRole(undefined)

            log.selectedId.value = 'a'
            await nextTick()

            expect(wrapper.find('.event-log').classes()).toContain('has-panel')
        })

        it('does not try to place a panel while the log is closed: the right side may not be there', async () => {
            mountWithRole('owner')
            await nextTick()

            expect(document.querySelector('aside')).toBeNull()
        })
    })
})
