import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { text } from '@/test-support/dom-queries'
import EventTable, { type EventRow } from './EventTable.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

const router = createRouter({ history: createMemoryHistory(), routes: viewlessRoutes([{ path: '/mails/:id', name: 'mail' }]) })

const row = (fields: Partial<EventRow> = {}): EventRow => ({
    id: 'a', time: '2023-02-13T09:49:25+01:00', to: { name: 'mail', params: { id: 'a' } }, ...fields,
})

function logModel() {
    return { selectedId: ref<string>(), onRowClick: vi.fn(), onLinkClick: vi.fn((e: MouseEvent) => e.preventDefault()) }
}

function mountTable(rows: EventRow[], props: { serviceColumn?: string, statusColumn?: string, durationColumn?: boolean, oneLine?: boolean } = {}, log = logModel()) {
    return mount(EventTable, {
        props: { log, rows, column: 'Mail', ...props },
        slots: {
            lead: ({ row }: { row: EventRow }) => h('span', `lead ${row.id}`),
            detail: ({ row }: { row: EventRow }) => `detail ${row.id}`,
        },
        global: { plugins: [router] },
    })
}

const headers = (wrapper: ReturnType<typeof mountTable>) => wrapper.findAll('th').map(x => x.text())
const cell = (wrapper: ReturnType<typeof mountTable>, column: string) => wrapper.get(`td.log-${column}`)

describe('EventTable', () => {
    beforeEach(async () => {
        await router.push('/mails/a')
    })

    it('has the time of day first, with the full time as tooltip, then the entry', () => {
        const wrapper = mountTable([row()])

        expect(headers(wrapper)).toEqual(['Time', 'Mail'])
        const time = cell(wrapper, 'time')
        expect(time.attributes('title')).toBe(formatDateTime('2023-02-13T09:49:25+01:00'))
        expect(time.text()).toMatch(/^02-13 \d\d:49:25$/)
        expect(wrapper.get('.log-time-below').text()).toBe(time.text())
    })

    it('has the service, status and duration column only where the log has them', () => {
        const wrapper = mountTable(
            [row({ service: 'Mail Server', status: 'Accepted', duration: 1234 })],
            { serviceColumn: 'Service', statusColumn: 'Status', durationColumn: true },
        )

        expect(headers(wrapper)).toEqual(['Time', 'Mail', 'Service', 'Status', 'Duration'])
        expect(cell(wrapper, 'service').text()).toBe('Mail Server')
        expect(cell(wrapper, 'service').attributes('title')).toBe('Mail Server')
        expect(cell(wrapper, 'status').text()).toBe('Accepted')
        expect(cell(wrapper, 'duration').text()).toBe('1.2 s')
    })

    it('links the first line to the full view, the second line is below it', () => {
        const wrapper = mountTable([row()])

        const link = wrapper.get('a.log-entry')
        expect(link.attributes('href')).toBe('/mails/a')
        expect(link.text()).toBe('lead a')
        expect(link.attributes('aria-describedby')).toBeUndefined()
        expect(wrapper.get('.log-detail').text()).toBe('detail a')
        expect(wrapper.find('.log-reason').exists()).toBe(false)
    })

    it('has a button as first line for an entry without a full view', () => {
        const wrapper = mountTable([row({ to: undefined })])

        expect(wrapper.find('a').exists()).toBe(false)
        expect(wrapper.get('button.log-entry').attributes('type')).toBe('button')
        expect(wrapper.get('button.log-entry').text()).toBe('lead a')
    })

    it.each([undefined, 'mail'])('shows the reason of a failed entry in place of the second line (to: %s)', to => {
        const reason = '2 validation errors:\n- /id: missing'
        const wrapper = mountTable([row({ to: to ? row().to : undefined, failure: { status: 'Rejected', reason } })])

        const line = wrapper.get('.log-reason')
        expect(line.classes()).toContain('error')
        expect(line.get('b').text()).toBe('Rejected:')
        expect(line.element.textContent).toBe(`Rejected: ${reason}`)
        expect(line.attributes('title')).toBe(`Rejected: ${reason}`)
        expect(wrapper.find('.log-detail').exists()).toBe(false)
        expect(wrapper.get('.log-entry').attributes('aria-describedby')).toBe(line.attributes('id'))
    })

    it('marks a client error as warning', () => {
        const wrapper = mountTable([row({ failure: { status: '400 Bad Request', reason: 'no' } })])

        expect(wrapper.get('.log-reason').classes()).toContain('warning')
    })

    describe('with a warning', () => {
        it('shows its reason in place of the second line, as a warning', () => {
            const wrapper = mountTable([row({ warning: 'retrying after a timeout' })])

            const line = wrapper.get('.log-reason')
            expect(line.classes()).toContain('warning')
            expect(line.element.textContent?.trim()).toBe('retrying after a timeout')
            expect(line.attributes('title')).toBe('retrying after a timeout')
            expect(wrapper.find('.log-detail').exists()).toBe(false)
            expect(wrapper.get('.log-entry').attributes('aria-describedby')).toBe(line.attributes('id'))
        })

        it('colors the status column as a warning', () => {
            const wrapper = mountTable([row({ status: 'Warning', warning: 'slow' })], { statusColumn: 'Status' })

            expect(cell(wrapper, 'status').classes()).toEqual(['log-status', 'warning'])
        })

        it('leaves the status of an entry without a warning as it was', () => {
            const wrapper = mountTable([row({ status: 'Success' })], { statusColumn: 'Status' })

            expect(cell(wrapper, 'status').classes()).toEqual(['log-status'])
        })

        it('gives way to a failure', () => {
            const wrapper = mountTable([row({ warning: 'slow', failure: { status: 'Rejected', reason: 'no' } })])

            expect(wrapper.get('.log-reason').classes()).toContain('error')
            expect(wrapper.get('.log-reason').text()).toContain('no')
            expect(wrapper.text()).not.toContain('slow')
        })
    })

    describe('with one line per row', () => {
        const mountOneLine = (fields: Partial<EventRow> = {}) => mountTable(
            [row({ status: 'Error', duration: 1234, failure: { status: 'Script error', reason: 'boom' }, ...fields })],
            { statusColumn: 'Status', durationColumn: true, oneLine: true },
        )

        it('has no second line: the first line says it all', () => {
            const wrapper = mountOneLine()

            expect(wrapper.find('.log-reason').exists()).toBe(false)
            expect(wrapper.find('.log-detail').exists()).toBe(false)
            expect(wrapper.get('a.log-entry').text()).toBe('lead a')
            expect(wrapper.get('a.log-entry').attributes('aria-describedby')).toBeUndefined()
        })

        it('has no second line for a warning either, but the status is still in its color', () => {
            const wrapper = mountOneLine({ failure: undefined, warning: 'slow' })

            expect(wrapper.find('.log-reason').exists()).toBe(false)
            expect(cell(wrapper, 'status').classes()).toContain('warning')
        })

        it('puts the duration before the status, which closes the row', () => {
            const wrapper = mountOneLine()

            expect(headers(wrapper)).toEqual(['Time', 'Mail', 'Duration', 'Status'])
            expect(wrapper.findAll('tbody td').map(td => td.classes()[0])).toEqual(['log-time', 'log-main', 'log-duration', 'log-status'])
            expect(cell(wrapper, 'duration').text()).toBe('1.2 s')
            expect(cell(wrapper, 'status').text()).toBe('Error')
        })

        it('is marked, so that the stylesheet can set the row in one line', () => {
            expect(mountOneLine().get('table').classes()).toContain('one-line')
        })

        it('keeps what the default has: the status in the color of the failure and the time below the line for little room', () => {
            const wrapper = mountOneLine({ failure: { status: 'Rejected', reason: 'no' } })

            expect(cell(wrapper, 'status').classes()).toContain('error')
            expect(wrapper.find('.log-time-below').exists()).toBe(true)
        })
    })

    it('has two lines and the status before the duration unless the log asks for one line', () => {
        const wrapper = mountTable([row({ status: 'ok', duration: 5 })], { statusColumn: 'Status', durationColumn: true })

        expect(headers(wrapper)).toEqual(['Time', 'Mail', 'Status', 'Duration'])
        expect(wrapper.get('table').classes()).not.toContain('one-line')
        expect(wrapper.find('.log-detail').exists()).toBe(true)
    })

    describe('with the effect that failed (failedIn)', () => {
        const effect = (failure: EventFailure) => mountTable([row({ status: '201', failure, failedIn: 'HTTP→' })], { statusColumn: 'Status' })

        it('puts the protocol of the effect in front of the reason', () => {
            const wrapper = effect({ status: '500 Internal Server Error', reason: 'dial tcp: refused' })

            const line = wrapper.get('.log-reason')
            expect(line.get('b').text()).toBe('HTTP→:')
            expect(line.element.textContent).toBe('HTTP→: dial tcp: refused')
            expect(line.classes()).toContain('error')
            expect(wrapper.find('.log-detail').exists()).toBe(false)
        })

        it('leaves the status of the root without a color', () => {
            const wrapper = effect({ status: '500 Internal Server Error', reason: 'dial tcp: refused' })

            expect(cell(wrapper, 'status').classes()).toEqual(['log-status'])
        })

        it('says the status of an effect without a reason', () => {
            const wrapper = effect({ status: 'Busy', reason: '' })

            expect(wrapper.get('.log-reason').element.textContent).toBe('HTTP→: Busy')
        })

        it('marks a client error of the effect as warning', () => {
            expect(effect({ status: '404 Not Found', reason: 'no' }).get('.log-reason').classes()).toContain('warning')
        })
    })

    describe('with a status column', () => {
        const mountStatus = (status: string, failure?: EventFailure) =>
            mountTable([row({ status, failure })], { statusColumn: 'Status' })

        it('marks a status that is the failure and shows the reason without the status', () => {
            const wrapper = mountStatus('Rejected', { status: 'Rejected', reason: 'Recipient is not known' })

            expect(cell(wrapper, 'status').classes()).toContain('error')
            expect(text(wrapper.get('.log-reason').element)).toBe('Recipient is not known')
            expect(wrapper.find('.log-reason b').exists()).toBe(false)
        })

        it('leaves the status of a script error without a color and names the script error', () => {
            const wrapper = mountStatus('Accepted', { status: 'Script error', reason: 'boom' })

            expect(cell(wrapper, 'status').classes()).toEqual(['log-status'])
            expect(wrapper.get('.log-reason').element.textContent).toBe('Script error: boom')
        })

        it('keeps the second line if the failure has no reason', () => {
            const wrapper = mountStatus('Rejected', { status: 'Rejected', reason: '' })

            expect(wrapper.find('.log-reason').exists()).toBe(false)
            expect(wrapper.get('.log-detail').text()).toBe('detail a')
        })

        it.each([
            ['EntryAlreadyExists', ['Entry', 'Already', 'Exists']],
            ['UNKNOWN_TOPIC', ['UNKNOWN_', 'TOPIC']],
            ['Success', ['Success']],
        ])('lets the status "%s" wrap between its words', (status, words) => {
            const td = cell(mountStatus(status), 'status')

            expect(td.text()).toBe(status)
            expect([...td.element.childNodes].filter(n => n.nodeType === Node.TEXT_NODE && n.textContent)
                .map(n => n.textContent)).toEqual(words)
            expect(td.findAll('wbr')).toHaveLength(words.length - 1)
        })
    })

    it('marks the selected row and names it for the panel and the keyboard', async () => {
        const log = logModel()
        const wrapper = mountTable([row(), row({ id: 'b' })], {}, log)
        const rows = wrapper.findAll('tbody tr')
        expect(rows.map(r => r.attributes('data-event-id'))).toEqual(['a', 'b'])
        expect(wrapper.find('[aria-selected]').exists()).toBe(false)

        log.selectedId.value = 'b'
        await wrapper.vm.$nextTick()

        expect(rows[1].attributes('aria-selected')).toBe('true')
        expect(rows[0].attributes('aria-selected')).toBeUndefined()
    })

    it('tells the log about clicks on a row and on its link', async () => {
        const log = logModel()
        const wrapper = mountTable([row()], {}, log)

        await wrapper.get('a.log-entry').trigger('click')

        expect(log.onLinkClick).toHaveBeenCalledOnce()
        expect(log.onRowClick).toHaveBeenCalledWith(expect.any(MouseEvent), 'a')
    })

    it('greys out a deleted entry', () => {
        const wrapper = mountTable([row({ deleted: true })])

        expect(wrapper.get('tbody tr').classes()).toContain('deleted')
    })
})
