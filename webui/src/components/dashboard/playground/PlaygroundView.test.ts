import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
const openInNewTab = vi.hoisted(() => vi.fn())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7), openInNewTab }) }))
// the modal needs a browser layout, hiding it tells the component as Bootstrap does
vi.mock('bootstrap', () => ({
  Modal: class {
    constructor(private el: HTMLElement) {}
    show() {}
    hide() { this.el.dispatchEvent(new Event('hidden.bs.modal')) }
    dispose() {}
  },
}))

// Monaco needs a browser. The stub shows the source in a textarea, so a test changes it as the editor does. Like Monaco it
// handles Ctrl/Cmd+Enter itself: it runs the script and tells the browser that the key is taken.
const goToError = vi.hoisted(() => vi.fn())
vi.mock('@/components/dashboard/playground/ScriptEditor.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { modelValue: { type: String, required: true }, fileName: String, markers: Array },
      emits: ['update:modelValue', 'run'],
      setup: (props, { emit, expose }) => {
        expose({ goToError })
        return () => h('textarea', {
          'aria-label': 'Script editor',
          value: props.modelValue,
          onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLTextAreaElement).value),
          onKeydown: (e: KeyboardEvent) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
              e.preventDefault()
              emit('run')
            }
          },
        })
      },
    }),
  }
})

let api: typeof import('@/test-support/playground-dashboard-api')
let PlaygroundView: typeof import('./PlaygroundView.vue').default
const mounted: VueWrapper[] = []

// The first poll of the output needs the list, the output and the events one after the other
async function settle() {
  for (let i = 0; i < 5; i++) {
    await flushPromises()
  }
}

// The address names what the view shows: the start page, or a script
async function mountView(enabled: boolean, location = '/playground') {
  const { wrapper, router } = await api.mountAt(PlaygroundView, { enabled }, location)
  mounted.push(wrapper)
  await settle()
  return Object.assign(wrapper, { router })
}

const orders = '/playground/orders.ts'

type View = VueWrapper
// Run shows its shortcut, which is not part of its name
const nameOf = (b: ReturnType<View['findAll']>[number]) => b.attributes('aria-label') ?? b.text().replace(b.find('.script-shortcut').exists() ? b.get('.script-shortcut').text() : '', '').trim()
const button = (view: View, name: string) => view.findAll('button').find(b => nameOf(b) === name)!
const menuItem = (view: View, name: string) => view.findAll('[role="menuitem"]').find(i => i.text() === name)!
const editor = (view: View) => view.find('textarea[aria-label="Script editor"]')
const scriptName = (view: View) => view.get('.script-switcher-button').text()
const status = (view: View) => view.get('.script-header > .script-status').text()
const outputEntries = (view: View) => view.findAll('[data-testid="output-entry"]')
const switchButton = (view: View, name: string) => view.get('.split-pane-switch').findAll('button').find(b => b.text().startsWith(name))!
const outputRequests = () => vi.mocked(fetch).mock.calls.filter(([input]) => String(input).includes('/output')).length
const scriptLinks = (view: View) => view.findAll('[aria-label="Your scripts"] a')
const storedNames = () => (JSON.parse(localStorage.getItem('playground-drafts') ?? '[]') as { name: string }[]).map(d => d.name)

async function create(view: View, name: string) {
  await button(view, 'Empty script').trigger('click')
  await view.get('input[name="name"]').setValue(name)
  await view.get('.modal form').trigger('submit')
  await flushPromises()
}

async function deleteScript(view: View, entry = 'Delete') {
  await button(view, 'More actions').trigger('click')
  await menuItem(view, entry).trigger('click')
  await flushPromises()
}

describe('PlaygroundView', () => {
  beforeEach(async () => {
    api = await loadPlaygroundDashboard()
    PlaygroundView = (await import('./PlaygroundView.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    vi.useRealTimers()
    resetDashboard()
  })

  describe('with the option off', () => {
    it('shows the start page without a list before a script is created', async () => {
      const view = await mountView(false)

      expect(view.find('[aria-label="Your scripts"]').exists()).toBe(false)
      expect(view.text()).toContain('Start from a template')
      expect(editor(view).exists()).toBe(false)
    })

    it('opens a new script under its own address', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      expect(view.router.currentRoute.value.fullPath).toBe(orders)
      expect(editor(view).exists()).toBe(true)
      expect(storedNames()).toEqual(['orders.ts'])
    })

    it('disables Run and says how to turn the option on', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      expect(button(view, 'Run').attributes('disabled')).toBeDefined()
      expect(view.get('[role="note"]').text()).toContain('Running scripts is turned off. Restart Mokapi with mokapi --api-playground')
    })

    it('does not ask Mokapi for scripts', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await mountView(false)
      await create(view, 'orders.ts')

      await vi.advanceTimersByTimeAsync(3000)

      const asked = vi.mocked(fetch).mock.calls.filter(([input]) => String(input).startsWith('/api/playground'))
      expect(asked).toEqual([])
    })
  })

  describe('where Run does not work', () => {
    it('disables Run and Stop in the demo and says that scripts can not run there', async () => {
      const { useDashboard } = await import('@/composables/dashboard')
      useDashboard().setMode('demo')
      const view = await mountView(true, orders)

      expect(button(view, 'Run again').attributes('disabled')).toBeDefined()
      expect(button(view, 'Stop').attributes('disabled')).toBeDefined()
      expect(view.get('[role="note"]').text()).toBe("Scripts can't run in the demo. You can edit and download them.")
    })

    it('disables Run and Stop without a connection, the download stays', async () => {
      const view = await mountView(true, orders)
      expect(button(view, 'Run again').attributes('disabled')).toBeUndefined()

      const connection = (await import('@/composables/connection')).useConnection()
      connection.start()
      vi.stubGlobal('fetch', () => Promise.reject(new TypeError('offline')))
      await connection.monitoredFetch('/api/info').catch(() => {})
      await flushPromises()
      connection.stop()

      expect(button(view, 'Run again').attributes('disabled')).toBeDefined()
      expect(button(view, 'Stop').attributes('disabled')).toBeDefined()
      expect(button(view, 'Download').attributes('disabled')).toBeUndefined()
    })
  })

  describe('addresses', () => {
    it('lists the scripts on the start page and opens one with a click', async () => {
      const view = await mountView(true)
      expect(editor(view).exists()).toBe(false)
      await view.findAll('button').find(b => b.text().startsWith('Show all'))!.trigger('click')
      expect(scriptLinks(view).map(a => a.text())).toContain('orders.ts')

      await scriptLinks(view).find(a => a.text() === 'orders.ts')!.trigger('click')
      await settle()

      expect(view.router.currentRoute.value.fullPath).toBe(orders)
      expect(editor(view).element).toHaveProperty('value', api.script.source)
    })

    it('leads from a script to the start page', async () => {
      const view = await mountView(true, orders)
      expect(view.get('a.script-back').attributes('href')).toBe('/playground')
    })

    it('shows the loading state for an unknown name until the first list is there, then Script not found', async () => {
      let release!: () => void
      const gate = new Promise<void>(resolve => { release = resolve })
      const stubbed = globalThis.fetch
      vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (String(input) === '/api/playground/scripts') await gate
        return stubbed(input, init)
      }))

      const view = await mountView(true, '/playground/gone.ts')
      expect(view.text()).toContain('Loading scripts...')
      expect(view.text()).not.toContain('Script not found')

      release()
      await settle()

      expect(view.text()).not.toContain('Loading scripts...')
      expect(view.get('h3').text()).toBe('Script not found')
      expect(view.text()).toContain('saved in the browser they were written in')
      expect(view.get('a').attributes('href')).toBe('/playground')
      expect(editor(view).exists()).toBe(false)
    })

    it('shows a script that runs in Mokapi only, without having it stored', async () => {
      const view = await mountView(true, '/playground/sensors.js')
      expect(scriptName(view)).toBe('sensors.js')
      expect(storedNames()).toEqual([])
    })

    it('does not wait for a list that is never asked for when the option is off', async () => {
      const view = await mountView(false, '/playground/gone.ts')
      expect(view.get('h3').text()).toBe('Script not found')
    })

    it('shows a draft at once, before the first list', async () => {
      localStorage.setItem('playground-drafts', JSON.stringify([{ name: 'mine.ts', source: 'const a = 1' }]))
      const view = await mountView(false, '/playground/mine.ts')
      expect(scriptName(view)).toBe('mine.ts')
    })
  })

  describe('switching', () => {
    it('opens another script from the switcher', async () => {
      const view = await mountView(true, orders)

      await view.get('.script-switcher-button').trigger('click')
      await view.findAll('.script-switcher [role="menuitem"]').find(i => i.text().startsWith('sensors.js'))!.trigger('click')
      await settle()

      expect(view.router.currentRoute.value.fullPath).toBe('/playground/sensors.js')
    })
  })

  describe('delete', () => {
    it('leads to the start page and offers Undo', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      await deleteScript(view)

      expect(view.router.currentRoute.value.fullPath).toBe('/playground')
      expect(storedNames()).toEqual([])
      expect(view.get('.undo-toast').text()).toBe('orders.ts deletedUndo')
    })

    it('brings the script back with its source and opens it after Undo', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')
      await editor(view).setValue('const answer = 42')
      await deleteScript(view)

      await button(view, 'Undo').trigger('click')
      await flushPromises()

      expect(view.router.currentRoute.value.fullPath).toBe(orders)
      expect(editor(view).element).toHaveProperty('value', 'const answer = 42')
      expect(view.find('.undo-toast').exists()).toBe(false)
    })

    it('takes the offer back after 8 seconds', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      const view = await mountView(false)
      await create(view, 'orders.ts')
      await deleteScript(view)
      expect(view.find('.undo-toast').exists()).toBe(true)

      await vi.advanceTimersByTimeAsync(8000)

      expect(view.find('.undo-toast').exists()).toBe(false)
    })

    it('says Stop and delete for a running script, and sends the stop', async () => {
      const view = await mountView(true, orders)

      await deleteScript(view, 'Stop and delete')

      expect(api.scriptRequests('DELETE')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: undefined }])
      expect(view.router.currentRoute.value.fullPath).toBe('/playground')
    })

    it('stays on the script when it can not be stopped, and says why', async () => {
      answerBefore(url => url.pathname === '/api/playground/scripts/orders.ts' ? new Response('{"message":"forbidden"}', { status: 403, headers: { 'Content-Type': 'application/json' } }) : undefined)
      const view = await mountView(true, orders)

      await deleteScript(view, 'Stop and delete')

      expect(view.router.currentRoute.value.fullPath).toBe(orders)
      expect(view.get('[role="alert"]').text()).toContain('forbidden')
      expect(view.find('.undo-toast').exists()).toBe(false)
    })
  })

  describe('rename', () => {
    async function rename(view: View, name: string) {
      await button(view, 'More actions').trigger('click')
      await menuItem(view, 'Rename').trigger('click')
      await view.get('input[name="name"]').setValue(name)
      await view.get('.modal form').trigger('submit')
      await flushPromises()
    }

    it('puts a renamed script under its new address, in the history entry and in a pin', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')
      const { usePinned } = await import('@/composables/pinned')
      usePinned().toggle('/playground/orders.ts')

      await rename(view, 'devices.js')

      expect(view.router.currentRoute.value.fullPath).toBe('/playground/devices.js')
      expect(scriptName(view)).toBe('devices.js')
      expect(usePinned().pinned.value).toEqual(['/playground/devices.js'])
      view.router.back()
      await flushPromises()
      expect(view.router.currentRoute.value.fullPath).toBe('/playground')
    })

    it('says before that a running script is stopped, and stops it', async () => {
      const view = await mountView(true, orders)
      await button(view, 'More actions').trigger('click')
      await menuItem(view, 'Rename').trigger('click')

      expect(view.get('[data-testid="name-notice"]').text()).toBe('The script runs under its old name. Renaming stops it, run it again afterwards.')
      await view.get('input[name="name"]').setValue('orders-2.ts')
      await view.get('.modal form').trigger('submit')
      await flushPromises()

      expect(api.scriptRequests('DELETE')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: undefined }])
      expect(view.router.currentRoute.value.fullPath).toBe('/playground/orders-2.ts')
    })
  })

  describe('Ctrl/Cmd+Enter', () => {
    function press(target: Element, init: KeyboardEventInit = { ctrlKey: true }) {
      const event = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true, ...init })
      target.dispatchEvent(event)
      return event
    }
    const puts = () => api.scriptRequests('PUT').map(r => r.path)

    it('runs the script of the editor once, the editor has handled the key', async () => {
      const view = await mountView(true, orders)

      const event = press(editor(view).element)
      await settle()

      expect(event.defaultPrevented).toBe(true)
      expect(puts()).toEqual(['/api/playground/scripts/orders.ts'])
    })

    it('runs the script when the focus is somewhere else in the view, with Cmd as well', async () => {
      const view = await mountView(true, orders)

      press(button(view, 'Download').element)
      await settle()
      press(button(view, 'Download').element, { metaKey: true })
      await settle()

      expect(puts()).toHaveLength(2)
    })

    it('sends the source that is shown', async () => {
      const view = await mountView(true, orders)
      await editor(view).setValue('const changed = true')

      press(button(view, 'Download').element)
      await settle()

      expect(api.scriptRequests('PUT')[0]!.body).toContain('const changed = true')
    })

    it('does not run again while the first run is not finished', async () => {
      const view = await mountView(true, orders)

      press(button(view, 'Download').element)
      press(button(view, 'Download').element)
      await settle()

      expect(puts()).toHaveLength(1)
    })

    it('does not run when Run is disabled, and leaves the key to the browser', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      press(button(view, 'Download').element)
      await settle()

      expect(puts()).toEqual([])
    })

    it('does nothing on the start page', async () => {
      const view = await mountView(true)

      press(view.get('.playground-start').element)
      await settle()

      expect(puts()).toEqual([])
    })

    it('does not take other keys', async () => {
      const view = await mountView(true, orders)

      const event = press(button(view, 'Download').element, { ctrlKey: false })
      await settle()

      expect(event.defaultPrevented).toBe(false)
      expect(puts()).toEqual([])
    })
  })

  describe('notices', () => {
    it('shows the load error of a script with its line, and goes to the line from the output', async () => {
      goToError.mockClear()
      const view = await mountView(true, '/playground/pricing.js')

      expect(view.get('[role="alert"]').text()).toContain('Script failed')
      expect(view.get('[role="alert"]').text()).toContain('Line 2: SyntaxError: Unexpected token =')
      expect(view.find('.script-notices [role="status"]').exists()).toBe(false)

      await switchButton(view, 'Output').trigger('click')
      await button(view, 'Go to line 2').trigger('click')
      await flushPromises()

      expect(view.get('.split-pane-switch [aria-pressed="true"]').text()).toBe('Script')
      expect(goToError).toHaveBeenCalledTimes(1)
    })

    it('has neither prefix nor button for an error without a line', async () => {
      const view = await mountView(true, '/playground/reports.js')

      const alert = view.get('[role="alert"]').text()
      expect(alert).toContain("can only import Mokapi modules")
      expect(alert).not.toContain('Line')
      expect(view.get('[role="alert"]').find('button').exists()).toBe(false)
    })

    it('keeps the reason of a rejected action when the view is mounted again, until Dismiss', async () => {
      answerBefore(url => url.pathname === '/api/playground/scripts/orders.ts' ? new Response('{"message":"forbidden"}', { status: 403, headers: { 'Content-Type': 'application/json' } }) : undefined)
      const first = await mountView(true, orders)
      await button(first, 'Stop').trigger('click')
      await flushPromises()
      expect(first.get('[role="alert"]').text()).toContain('forbidden')
      first.unmount()

      const again = await mountView(true, orders)
      expect(again.get('[role="alert"]').text()).toContain('forbidden')

      await button(again, 'Dismiss').trigger('click')
      expect(again.find('[role="alert"]').exists()).toBe(false)
    })

    it('does not show the reason for another script', async () => {
      answerBefore(url => url.pathname === '/api/playground/scripts/orders.ts' ? new Response('{"message":"forbidden"}', { status: 403, headers: { 'Content-Type': 'application/json' } }) : undefined)
      const first = await mountView(true, orders)
      await button(first, 'Stop').trigger('click')
      await flushPromises()

      const other = await mountView(true, '/playground/payments.ts')

      expect(other.find('[role="alert"]').exists()).toBe(false)
    })

    it('is cleared by the next run', async () => {
      let rejecting = true
      answerBefore(url => rejecting && url.pathname === '/api/playground/scripts/orders.ts' ? new Response('{"message":"forbidden"}', { status: 403, headers: { 'Content-Type': 'application/json' } }) : undefined)
      const view = await mountView(true, orders)
      await button(view, 'Stop').trigger('click')
      await flushPromises()
      expect(view.find('[role="alert"]').exists()).toBe(true)
      rejecting = false

      await button(view, 'Run again').trigger('click')
      await flushPromises()

      expect(view.find('[role="alert"]').exists()).toBe(false)
    })
  })

  describe('with the option on', () => {
    it('shows the status of the script and that it differs from the running one', async () => {
      const view = await mountView(true, orders)
      expect(status(view)).toBe('running')
      expect(view.text()).not.toContain('You changed the script')

      await editor(view).setValue(`// changed\n${api.script.source}`)

      expect(view.get('.script-notices [role="status"]').text()).toContain('You changed the script. Mokapi still runs the version of')
    })

    it('puts the running version back with Discard changes', async () => {
      const view = await mountView(true, orders)
      await editor(view).setValue(`// changed\n${api.script.source}`)

      await button(view, 'Discard changes').trigger('click')

      expect(editor(view).element).toHaveProperty('value', api.script.source)
      expect(view.find('.script-notices [role="status"]').exists()).toBe(false)
    })

    it('sends a DELETE for the running script when Stop is clicked', async () => {
      const view = await mountView(true, orders)
      expect(button(view, 'Stop').attributes('disabled')).toBeUndefined()

      await button(view, 'Stop').trigger('click')
      await flushPromises()

      expect(api.scriptRequests('DELETE')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: undefined }])
    })

    it('keeps the lines of an entry whose event is gone, says so and links no event', async () => {
      const gone = api.lines[2].eventId
      answerBefore(url => url.pathname === `/api/events/${gone}` ? new Response('not found', { status: 404 }) : undefined)

      const view = await mountView(true, orders)

      const entry = outputEntries(view)[1]!
      expect(text(entry.element)).toContain('Event no longer available')
      expect(text(entry.element)).toContain('order requested')
      expect(entry.find('a').exists()).toBe(false)
    })

    it('shows an entry per load, request and silent request, the newest first, and counts them in the switch', async () => {
      const view = await mountView(true, orders)

      expect(outputEntries(view).map(e => e.get('.output-entry-title').text())).toEqual(['/requestWithParams', '/pet', 'Script loaded'])
      expect(outputEntries(view)[0].text()).toContain('No output')
      expect(switchButton(view, 'Output').text()).toBe('Output 3')
    })

    it('opens the event of an entry in a new dashboard tab and stays on the script', async () => {
      openInNewTab.mockReset()
      const view = await mountView(true, orders)

      await outputEntries(view)[1].get('a').trigger('click')

      expect(openInNewTab).toHaveBeenCalledExactlyOnceWith('/http/requests/9e058601-562a-4063-a3b2-066ba624893a')
      expect(view.router.currentRoute.value.fullPath).toBe(orders)
    })

    it('counts a failed load once, in the header and in the switch', async () => {
      const view = await mountView(true, '/playground/pricing.js')

      expect(view.get('.playground-output-errors').text()).toBe('1 error')
      expect(view.get('.split-pane-errors').text()).toBe('1 error')
      expect(outputEntries(view)).toHaveLength(1)
      expect(text(outputEntries(view)[0].element)).toContain('Script failed')
      expect(text(outputEntries(view)[0].element)).toContain('Line 2: SyntaxError: Unexpected token =')
    })

    it('shows the load and asks for a request while a script runs and has handled nothing', async () => {
      const view = await mountView(true, '/playground/sensors.js')

      expect(outputEntries(view)).toHaveLength(1)
      expect(view.get('.output-hint').text()).toContain('Send a request to one of your mocks')
    })

    it('asks to run a script that is not running', async () => {
      const view = await mountView(true, '/playground')
      await create(view, 'draft.ts')

      expect(view.get('.playground-output .state-message h3').text()).toBe('Not running')
      expect(view.find('.playground-output-clear').exists()).toBe(false)
    })

    it('hands the scroll position of the output to the next view of the script', async () => {
      const view = await mountView(true, orders)
      const panel = (v: View) => v.getComponent({ name: 'OutputPanel' })
      panel(view).vm.$emit('update:place', { top: 120, anchor: { key: 'k', offset: 10 } })
      view.unmount()

      expect(panel(await mountView(true, orders)).props('place')).toEqual({ top: 120, anchor: { key: 'k', offset: 10 } })
    })

    // the panel reads its place only when it is built
    it('builds the output again for another script, each has a place of its own', async () => {
      const view = await mountView(true, orders)
      const panel = () => view.getComponent({ name: 'OutputPanel' })
      const first = panel().element

      await view.router.push('/playground/sensors.js')
      await settle()

      expect(scriptName(view)).toBe('sensors.js')
      expect(panel().element).not.toBe(first)
    })

    it('clears the output, and the cleared lines stay away', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await mountView(true, orders)
      expect(outputEntries(view)).toHaveLength(3)

      await view.findAll('button').find(b => b.text() === 'Clear')!.trigger('click')
      expect(outputEntries(view)).toHaveLength(0)
      expect(view.get('.playground-output .state-message h3').text()).toBe('Waiting for a request')
      expect(view.find('.playground-output-clear').exists()).toBe(false)

      // two more polls: nothing new arrives
      const polled = outputRequests()
      await vi.advanceTimersByTimeAsync(2000)
      await settle()
      expect(outputRequests()).toBe(polled + 2)
      expect(outputEntries(view)).toHaveLength(0)
    })
  })
})
