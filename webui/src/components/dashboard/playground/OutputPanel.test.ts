import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'
import type { OutputEvent } from '@/composables/timeline'
import type { OutputLine } from '@/composables/playground-entries'
import type { PlaygroundScriptError } from '@/composables/playground-drafts'
import type { DraftStatus } from '@/composables/playground-drafts'
import type { ReadingPlace } from '@/composables/use-kept-scroll'
import type { ShownEntry } from '@/composables/playground-output'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
const openInNewTab = vi.hoisted(() => vi.fn())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7), openInNewTab }) }))

let api: typeof import('@/test-support/playground-dashboard-api')
let entries: typeof import('@/composables/playground-entries')
let OutputPanel: typeof import('./OutputPanel.vue').default
const mounted: VueWrapper[] = []

let seq = 0
function line(over: Partial<OutputLine> = {}): OutputLine {
  seq++
  return { seq, run: 1, restart: 0, time: '2024-12-01T10:00:00Z', level: 'log', message: `line ${seq}`, ...over }
}
const loaded = (over: Partial<OutputLine> = {}) => line({ kind: 'loaded', message: 'orders.ts loaded', ...over })
const failed = (message: string, over: Partial<OutputLine> = {}) => line({ kind: 'failed', level: 'error', message, ...over })
const handled = (eventId: string, over: Partial<OutputLine> = {}) => line({ kind: 'handled', message: '', eventId, ...over })
const logged = (eventId: string, message: string, over: Partial<OutputLine> = {}) => line({ eventId, message, ...over })

const httpEvent: OutputEvent = {
  label: 'HTTP', title: 'GET /pet/42?verbose=true', method: 'GET', target: '/pet/42?verbose=true', url: 'http://127.0.0.1:18080/pet/42?verbose=true',
  status: { text: '200' }, view: { route: 'httpRequest', params: { id: 'e1' } },
}
const kafkaEvent: OutputEvent = { label: 'Kafka', title: 'order.created key 4711', target: 'order.created', view: { route: 'kafkaMessage', params: { id: 'k1' } } }
const jobEvent: OutputEvent = { label: 'Job', title: 'sync (every 5s)', view: { route: 'job', params: { id: '7001' } } }
const rejectedMail: OutputEvent = { label: 'Mail', title: 'a@b.c', status: { text: 'Rejected' }, tone: 'error' }

// What the output composable hands to the panel: the entries of the lines, with the event that is known of each
function shown(lines: OutputLine[], known: Record<string, OutputEvent | 'gone'> = {}, opened: string[] = []): ShownEntry[] {
  return entries.entriesOf(lines).map(entry => {
    const event = entry.eventId ? known[entry.eventId] : undefined
    const isOpened = opened.includes(entry.key)
    return {
      ...entry, opened: isOpened, cut: entries.cutLines(entry.lines, isOpened),
      event: event === 'gone' ? undefined : event, gone: event === 'gone',
    }
  })
}

interface Props {
  entries: ShownEntry[]
  errors?: number
  mode?: 'ready' | 'off' | 'demo'
  status?: DraftStatus
  error?: PlaygroundScriptError
  place?: ReadingPlace
}

async function mountPanel(props: Props) {
  const { wrapper, router } = await api.mountAt(OutputPanel, { errors: 0, mode: 'ready', status: 'running', ...props })
  mounted.push(wrapper)
  return Object.assign(wrapper, { router })
}

const items = (view: VueWrapper) => view.findAll('[data-testid="output-entry"]')
const titles = (view: VueWrapper) => items(view).map(i => text(i.get('.output-entry-head').element))
const linesOf = (entry: ReturnType<typeof items>[number]) => entry.findAll('[data-testid="output-line"]').map(l => text(l.element))

describe('OutputPanel', () => {
  beforeEach(async () => {
    seq = 0
    openInNewTab.mockReset()
    api = await loadPlaygroundDashboard()
    entries = await import('@/composables/playground-entries')
    OutputPanel = (await import('./OutputPanel.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  describe('header', () => {
    it('is named Output and counts nothing without an error', async () => {
      const view = await mountPanel({ entries: shown([loaded()]) })

      expect(view.get('h3').text()).toBe('Output')
      expect(view.find('.playground-output-errors').exists()).toBe(false)
    })

    it.each([[1, '1 error'], [2, '2 errors']])('says %s as %s', async (count, label) => {
      const view = await mountPanel({ entries: shown([loaded()]), errors: count })

      expect(view.get('.playground-output-errors').text()).toBe(label)
    })

    it('has Clear only where there is something to clear', async () => {
      const empty = await mountPanel({ entries: [] })
      expect(empty.findAll('button').map(b => b.text())).toEqual([])

      const view = await mountPanel({ entries: shown([loaded()]) })
      await view.get('button').trigger('click')

      expect(view.get('button').text()).toBe('Clear')
      expect(view.emitted('clear')).toHaveLength(1)
    })
  })

  describe('entries', () => {
    it('keeps the order it gets, the newest first, each with its time', async () => {
      const view = await mountPanel({ entries: shown([loaded(), handled('e1', { time: '2024-12-01T10:00:05Z' })], { e1: httpEvent }) })

      const first = items(view)[0].get('time')
      expect(titles(view)[0]).toContain('GET /pet/42?verbose=true')
      expect(titles(view)[1]).toContain('Script loaded')
      expect(first.attributes('datetime')).toBe('2024-12-01T10:00:05Z')
      expect(first.text()).toMatch(/^\d\d:\d\d:05$/)
    })

    it('is a list of entries', async () => {
      const view = await mountPanel({ entries: shown([loaded(), handled('e1')], { e1: httpEvent }) })

      expect(view.get('[role="group"] > ol').findAll(':scope > li')).toHaveLength(2)
    })

    it('shows the load of a script without a line with its title only, no No output', async () => {
      const view = await mountPanel({ entries: shown([loaded()]) })

      expect(titles(view)).toEqual([expect.stringContaining('Script loaded')])
      expect(items(view)[0].text()).not.toContain('No output')
    })

    it('shows what the script logged outside of its handlers in its load', async () => {
      const view = await mountPanel({ entries: shown([line({ message: 'connecting' }), loaded(), line({ message: 'ready' })]) })

      expect(linesOf(items(view)[0])).toEqual(['connecting', 'ready'])
    })

    it('says Script failed in the color of an error, with the line from the script', async () => {
      const failure = 'SyntaxError: Unexpected token ='
      const view = await mountPanel({ entries: shown([failed(failure)]), status: 'error', error: { message: failure, line: 2, column: 7 } })

      const item = items(view)[0]
      expect(item.get('.output-entry-title').text()).toBe('Script failed')
      expect(item.get('.output-entry-title').classes()).toContain('is-error')
      expect(linesOf(item)).toEqual(['Line 2: SyntaxError: Unexpected token ='])
    })

    it('has no prefix for a load error without a line', async () => {
      const view = await mountPanel({ entries: shown([failed('cannot import axios')]), status: 'error', error: { message: 'cannot import axios', line: 0 } })

      expect(linesOf(items(view)[0])).toEqual(['cannot import axios'])
    })

    it('puts the line of the error only on the newest failed load', async () => {
      const failure = 'SyntaxError'
      const older = failed(failure, { run: 1 })
      const newer = failed(failure, { run: 2 })
      const view = await mountPanel({ entries: shown([older, newer]), status: 'error', error: { message: failure, line: 2 } })

      expect(items(view).map(i => linesOf(i))).toEqual([['Line 2: SyntaxError'], ['SyntaxError']])
    })

    it('shows an HTTP request with method, path and query as sent, and its status', async () => {
      const view = await mountPanel({ entries: shown([logged('e1', 'order requested')], { e1: httpEvent }) })

      const item = items(view)[0]
      expect(item.get('.badge').text()).toBe('GET')
      expect(item.get('.badge').classes()).toEqual(expect.arrayContaining(['operation', 'get']))
      expect(item.get('.output-entry-title').text()).toBe('/pet/42?verbose=true')
      expect(item.get('.output-entry-status').text()).toBe('200')
      expect(linesOf(item)).toEqual(['order requested'])
    })

    it('shows the status of a failed request in its color, and still as text', async () => {
      const event: OutputEvent = { ...httpEvent, status: { text: '404' }, tone: 'warning' }
      const view = await mountPanel({ entries: shown([handled('e1')], { e1: event }) })

      expect(view.get('.output-entry-status').text()).toBe('404')
      expect(view.get('.output-entry-status').classes()).toContain('is-warning')
    })

    it('shows a message with the label of its protocol and its title', async () => {
      const view = await mountPanel({ entries: shown([logged('k1', 'stock changed')], { k1: kafkaEvent }) })

      const item = items(view)[0]
      expect(item.get('.badge').text()).toBe('Kafka')
      expect(item.get('.output-entry-title').text()).toBe('order.created key 4711')
    })

    it('shows a job run with Job and its schedule', async () => {
      const view = await mountPanel({ entries: shown([logged('7001', 'sync started')], { '7001': jobEvent }) })

      expect(text(items(view)[0].get('.output-entry-head').element)).toContain('Job sync (every 5s)')
    })

    it('shows the time and the lines of an event that is not there yet, without a title and a link', async () => {
      const view = await mountPanel({ entries: shown([logged('e1', 'charging')]) })

      const item = items(view)[0]
      expect(item.find('a').exists()).toBe(false)
      expect(item.find('.badge').exists()).toBe(false)
      expect(item.find('.output-entry-title').exists()).toBe(false)
      expect(item.get('.output-entry-head').text()).toBe(item.get('time').text())
      expect(item.text()).not.toContain('Event no longer available')
      expect(item.find('time').exists()).toBe(true)
      expect(linesOf(item)).toEqual(['charging'])
    })

    it('starts a line with its text, a blank before it would indent it, and puts one blank between the level and the text', async () => {
      const view = await mountPanel({ entries: shown([
        logged('e1', 'charging'), logged('e1', 'declined', { level: 'error' }),
      ], { e1: httpEvent }) })

      expect(view.findAll('[data-testid="output-line"]').map(l => l.element.textContent)).toEqual(['charging', 'error declined'])
    })

    it('says that the event is gone, keeps its lines and has no link', async () => {
      const view = await mountPanel({ entries: shown([logged('e1', 'order archived')], { e1: 'gone' }) })

      const item = items(view)[0]
      expect(item.get('.output-entry-head').text()).toContain('Event no longer available')
      expect(item.find('a').exists()).toBe(false)
      expect(linesOf(item)).toEqual(['order archived'])
    })

    it('shows a rejected mail with its title, without a link and without the text about the missing event', async () => {
      const view = await mountPanel({ entries: shown([handled('m1')], { m1: rejectedMail }) })

      const item = items(view)[0]
      expect(item.get('.output-entry-title').text()).toBe('a@b.c')
      expect(item.get('.output-entry-status').text()).toBe('Rejected')
      expect(item.find('a').exists()).toBe(false)
      expect(item.text()).not.toContain('Event no longer available')
    })

    it('says No output for a request that logged nothing, and only there', async () => {
      const view = await mountPanel({ entries: shown([loaded(), handled('e1'), logged('k1', 'stock changed')], { e1: httpEvent, k1: kafkaEvent }) })

      expect(items(view).map(i => i.text().includes('No output'))).toEqual([false, true, false])
    })

    it('says No output also while the event is pending', async () => {
      const view = await mountPanel({ entries: shown([handled('e1')]) })

      expect(items(view)[0].text()).toContain('No output')
    })

    it('shows an error with its word and a warning with its word, not by color alone', async () => {
      const view = await mountPanel({ entries: shown([
        logged('e1', 'no order id', { level: 'warn' }), logged('e1', 'payment declined', { level: 'error' }), logged('e1', 'done', { level: 'info' }),
      ], { e1: httpEvent }) })

      const [warn, error, info] = items(view)[0].findAll('[data-testid="output-line"]')
      expect([text(warn.element), warn.classes()]).toEqual(['warn no order id', expect.arrayContaining(['is-warn'])])
      expect([text(error.element), error.classes()]).toEqual(['error payment declined', expect.arrayContaining(['is-error'])])
      expect(text(info.element)).toBe('done')
    })

    it('does not make the list a live region', async () => {
      const view = await mountPanel({ entries: shown([loaded(), logged('e1', 'a')], { e1: httpEvent }) })

      expect(view.find('[aria-live], [role="status"], [role="log"], [role="alert"]').exists()).toBe(false)
    })
  })

  describe('a long output', () => {
    const long = (count: number, errorAt: number[] = []) => [
      ...Array.from({ length: count }, (_, i) => logged('e1', `step ${i + 1}`, { level: errorAt.includes(i) ? 'error' : 'log' })),
    ]
    const key = (lines: OutputLine[]) => entries.entriesOf(lines)[0].key
    const rows = (view: VueWrapper) => items(view)[0].findAll('[data-testid="output-line"]')

    it('is cut after five lines with the errors, and says what is left out', async () => {
      const lines = long(28, [19])
      const view = await mountPanel({ entries: shown(lines, { e1: httpEvent }), errors: 1 })

      expect(rows(view).map(r => text(r.element)!.replace('error ', ''))).toEqual(['step 1', 'step 2', 'step 3', 'step 4', 'step 5', 'step 20'])
      expect(items(view)[0].get('.output-gap').text()).toBe('14 lines hidden')
      const button = items(view)[0].get('.output-more')
      expect(button.text()).toBe('Show 22 more')
      expect(button.attributes('aria-expanded')).toBe('false')
    })

    it('says 1 line hidden in the singular', async () => {
      const view = await mountPanel({ entries: shown(long(8, [6]), { e1: httpEvent }) })

      expect(items(view)[0].get('.output-gap').text()).toBe('1 line hidden')
    })

    it('shows six lines in full, without a button', async () => {
      const view = await mountPanel({ entries: shown(long(6), { e1: httpEvent }) })

      expect(rows(view)).toHaveLength(6)
      expect(items(view)[0].find('.output-more').exists()).toBe(false)
    })

    it('tells the key of the entry when the button is pressed', async () => {
      const lines = long(10)
      const view = await mountPanel({ entries: shown(lines, { e1: httpEvent }) })

      await items(view)[0].get('.output-more').trigger('click')

      expect(view.emitted('toggle')).toEqual([[key(lines)]])
    })

    it('shows everything once it is opened, and offers to show less', async () => {
      const lines = long(28, [19])
      const view = await mountPanel({ entries: shown(lines, { e1: httpEvent }, [key(lines)]) })

      expect(rows(view)).toHaveLength(28)
      expect(items(view)[0].find('.output-gap').exists()).toBe(false)
      const button = items(view)[0].get('.output-more')
      expect(button.text()).toBe('Show less')
      expect(button.attributes('aria-expanded')).toBe('true')
    })
  })

  describe('the link of an event', () => {
    it('is a real link to the page of the event', async () => {
      const view = await mountPanel({ entries: shown([handled('e1')], { e1: httpEvent }) })

      expect(items(view)[0].get('a').attributes('href')).toBe('/http/requests/e1')
    })

    it('has the whole URL in its tooltip and says that it opens a new tab', async () => {
      const view = await mountPanel({ entries: shown([handled('e1')], { e1: httpEvent }) })

      const link = items(view)[0].get('a')
      expect(link.attributes('title')).toBe('http://127.0.0.1:18080/pet/42?verbose=true, opens in a new tab')
      expect(text(link.element)).toBe('GET /pet/42?verbose=true (opens in a new tab)')
    })

    it('has the title of any other event in its tooltip', async () => {
      const view = await mountPanel({ entries: shown([handled('k1')], { k1: kafkaEvent }) })

      expect(items(view)[0].get('a').attributes('title')).toBe('order.created key 4711, opens in a new tab')
    })

    it('opens the event in a new dashboard tab with a plain click, and does not leave the script', async () => {
      const view = await mountPanel({ entries: shown([handled('e1')], { e1: httpEvent }) })
      const before = view.router.currentRoute.value.fullPath

      const click = new MouseEvent('click', { bubbles: true, cancelable: true })
      items(view)[0].get('a').element.dispatchEvent(click)
      await flushPromises()

      expect(openInNewTab).toHaveBeenCalledExactlyOnceWith('/http/requests/e1')
      expect(click.defaultPrevented).toBe(true)
      expect(view.router.currentRoute.value.fullPath).toBe(before)
    })

    it('links the demo pages in the demo', async () => {
      const { useDashboard } = await import('@/composables/dashboard')
      useDashboard().setMode('demo')
      const view = await mountPanel({ entries: shown([handled('e1')], { e1: httpEvent }) })

      expect(items(view)[0].get('a').attributes('href')).toBe('/http/requests/e1')
    })
  })

  describe('the place where the user reads', () => {
    // jsdom has no layout: a list with a height that is scrolled by 120 px
    let position: number
    beforeEach(() => {
      position = 120
      vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(300)
      vi.spyOn(HTMLElement.prototype, 'scrollTop', 'get').mockImplementation(() => position)
      vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set').mockImplementation((value: number) => { position = value })
    })
    afterEach(() => vi.restoreAllMocks())

    it('is handed to the one who shows the output again', async () => {
      const view = await mountPanel({ entries: shown([loaded()]) })

      position = 200
      await view.get('.output-scroll').trigger('scroll')

      expect(view.emitted('update:place')?.slice(-1)).toEqual([[{ top: 200 }]])
    })

    it('is put back when the output is shown again', async () => {
      position = 0
      await mountPanel({ entries: shown([loaded()]), place: { top: 120 } })

      expect(position).toBe(120)
    })
  })

  describe('without an entry', () => {
    it('asks to run a script that never ran', async () => {
      const view = await mountPanel({ entries: [], status: 'stopped' })

      expect(view.get('.state-message h3').text()).toBe('Not running')
      expect(view.text()).toContain('Run the script. What it logs and every error shows up here.')
    })

    it.each(['off', 'demo'] as const)('says that output appears when a script runs where the option is %s', async (mode) => {
      const view = await mountPanel({ entries: [], status: 'stopped', mode })

      expect(view.get('.state-message h3').text()).toBe('No output')
      expect(view.text()).toContain('Output appears when a script runs.')
    })

    it('waits for a request of a script that runs, also after Clear', async () => {
      const view = await mountPanel({ entries: [], status: 'running' })

      expect(view.get('.state-message h3').text()).toBe('Waiting for a request')
      expect(view.find('button').exists()).toBe(false)
    })
  })

  describe('a script that runs and has handled nothing yet', () => {
    it('shows its load and the hint to send a request', async () => {
      const view = await mountPanel({ entries: shown([loaded()]), status: 'running' })

      expect(titles(view)).toEqual([expect.stringContaining('Script loaded')])
      expect(view.get('.output-hint').text()).toBe('The script is active. Send a request to one of your mocks to see here what the script does with it.')
    })

    it('has no hint once something was handled', async () => {
      const view = await mountPanel({ entries: shown([loaded(), handled('e1')], { e1: httpEvent }), status: 'running' })

      expect(view.find('.output-hint').exists()).toBe(false)
    })

    it('does not claim that a failed script is active', async () => {
      const view = await mountPanel({ entries: shown([failed('boom')]), status: 'error', error: { message: 'boom' } })

      expect(view.find('.output-hint').exists()).toBe(false)
      expect(view.text()).not.toContain('active')
    })

    it('keeps the output of a stopped script and does not say that it waits', async () => {
      const view = await mountPanel({ entries: shown([loaded(), handled('e1')], { e1: httpEvent }), status: 'stopped' })

      expect(items(view)).toHaveLength(2)
      expect(view.find('.output-hint').exists()).toBe(false)
      expect(view.text()).not.toContain('Waiting for a request')
    })
  })
})
