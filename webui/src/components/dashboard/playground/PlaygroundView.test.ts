import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadPlaygroundDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

// Monaco needs a browser. The stub shows the source in a textarea, so a test changes it as the editor does.
vi.mock('@/components/dashboard/playground/ScriptEditor.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { modelValue: { type: String, required: true }, fileName: String, markers: Array },
      emits: ['update:modelValue'],
      setup: (props, { emit }) => () => h('textarea', {
        'aria-label': 'Script editor',
        value: props.modelValue,
        onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLTextAreaElement).value),
      }),
    }),
  }
})

let api: typeof import('@/test-support/playground-dashboard-api')
let PlaygroundView: typeof import('./PlaygroundView.vue').default

// The first poll of the output needs the list, the output and the events one after the other
async function settle() {
  for (let i = 0; i < 5; i++) {
    await flushPromises()
  }
}

async function mountView(enabled: boolean) {
  const { wrapper } = await api.mountAt(PlaygroundView, { enabled })
  await settle()
  return wrapper
}

type View = VueWrapper
const button = (view: View, name: string) => view.findAll('button').find(b => b.text() === name)!
const editor = (view: View) => view.find('textarea[aria-label="Script editor"]')
const status = (view: View) => view.get('[aria-label="Status"]').text()
const outputLines = (view: View) => view.findAll('[data-testid="output-line"]')
const outputRequests = () => vi.mocked(fetch).mock.calls.filter(([input]) => String(input).includes('/output')).length
const scriptNames = (view: View) => view.findAll('[aria-label="Scripts"] li').map(li => li.text())

async function create(view: View, name: string) {
  await button(view, 'New').trigger('click')
  await view.findAll('[role="menuitem"]').find(i => i.text() === 'Empty')!.trigger('click')
  await view.get('input[aria-label="Name"]').setValue(name)
  await view.get('form[aria-label="Script name"]').trigger('submit')
  await flushPromises()
}

describe('PlaygroundView', () => {
  beforeEach(async () => {
    api = await loadPlaygroundDashboard()
    PlaygroundView = (await import('./PlaygroundView.vue')).default
  })

  afterEach(() => {
    vi.useRealTimers()
    resetDashboard()
  })

  describe('with the option off', () => {
    it('has no script before one is created', async () => {
      const view = await mountView(false)

      expect(view.text()).toContain('No script yet')
      expect(editor(view).exists()).toBe(false)
    })

    it('disables Run and Stop and says how to turn the option on', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      expect(button(view, 'Run').attributes('disabled')).toBeDefined()
      expect(button(view, 'Stop').attributes('disabled')).toBeDefined()
      expect(view.get('[data-testid="playground-hint"]').text()).toBe('Start Mokapi with --api-playground to run scripts')
    })

    it('does not ask Mokapi for scripts', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await mountView(false)
      await create(view, 'orders.ts')

      await vi.advanceTimersByTimeAsync(3000)

      const asked = vi.mocked(fetch).mock.calls.filter(([input]) => String(input).startsWith('/api/playground'))
      expect(asked).toEqual([])
    })

    it('rejects a name that is taken or invalid and creates no script', async () => {
      const view = await mountView(false)
      await create(view, 'orders.ts')

      await create(view, 'orders.ts')
      expect(view.get('.invalid-feedback').text()).toContain('already exists')

      await view.get('input[aria-label="Name"]').setValue('orders')
      await view.get('form[aria-label="Script name"]').trigger('submit')
      await flushPromises()

      expect(view.get('.invalid-feedback').text()).toContain('must end with .js or .ts')
      expect(scriptNames(view)).toEqual(['orders.ts'])
    })
  })

  describe('with the option on', () => {
    it('shows modified when the editor differs from the running script', async () => {
      const view = await mountView(true)
      expect(status(view)).toBe('running')
      expect(view.text()).not.toContain('modified')

      await editor(view).setValue(`// changed\n${api.script.source}`)

      expect(view.text()).toContain('modified')
    })

    it('sends a DELETE for the running script when Stop is clicked', async () => {
      const view = await mountView(true)
      expect(button(view, 'Stop').attributes('disabled')).toBeUndefined()

      await button(view, 'Stop').trigger('click')
      await flushPromises()

      expect(api.scriptRequests('DELETE')).toEqual([{ path: '/api/playground/scripts/orders.ts', body: undefined }])
    })

    it('says so when the event of a line is gone, and links no event', async () => {
      const gone = api.lines[2].eventId
      answerBefore(url => url.pathname === `/api/events/${gone}` ? new Response('not found', { status: 404 }) : undefined)

      const view = await mountView(true)

      const line = outputLines(view)[2]!
      expect(text(line.element)).toContain('Event not found')
      expect(line.find('a').exists()).toBe(false)
    })

    it('clears the output, and the cleared lines stay away', async () => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await mountView(true)
      expect(outputLines(view)).toHaveLength(3)

      await view.findAll('button').find(b => b.text() === 'Clear')!.trigger('click')
      expect(outputLines(view)).toHaveLength(0)

      // two more polls: nothing new arrives
      const polled = outputRequests()
      await vi.advanceTimersByTimeAsync(2000)
      await settle()
      expect(outputRequests()).toBe(polled + 2)
      expect(outputLines(view)).toHaveLength(0)
    })
  })
})
