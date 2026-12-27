import dayjs from 'dayjs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let HttpOverrideCard: typeof import('./HttpOverrideCard.vue').default
let apps: typeof import('@/test-support/http-dashboard-api').apps
let setMode: (mode: 'live' | 'demo') => void

const path = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
// POST of the long path: responses default, 400 and 200, and an active override in the mock
const mockOperation = () => apps.find(a => a.name === 'Swagger Petstore')!.paths.find(p => p.path === path)!.operations[0] as unknown as HttpOperation
const withoutOverride = () => ({ ...mockOperation(), override: undefined })

const fetchStub = vi.fn()

function answer(status: number, body?: object) {
  fetchStub.mockResolvedValue(new Response(body ? JSON.stringify(body) : null, { status, headers: body ? { 'Content-Type': 'application/json' } : {} }))
}

function mountCard(operation: HttpOperation = mockOperation()) {
  return mount(HttpOverrideCard, { props: { serviceName: 'Swagger Petstore', path, operation } })
}

// Without an active override the card is one line, the form opens with its heading.
async function mountOpen(operation: HttpOperation = mockOperation()) {
  const card = mountCard(operation)
  if (!card.find('form').exists()) {
    await toggle(card).trigger('click')
  }
  return card
}

const toggle = (card: ReturnType<typeof mountCard>) => card.get('button[aria-controls]')
const select = (card: ReturnType<typeof mountCard>) => card.get('#override-status')
const delay = (card: ReturnType<typeof mountCard>) => card.get('#override-delay')
const apply = (card: ReturnType<typeof mountCard>) => card.findAll('button').find(b => b.text() === 'Apply')!
const remove = (card: ReturnType<typeof mountCard>) => card.findAll('button').find(b => b.text() === 'Remove')!
const submit = (card: ReturnType<typeof mountCard>) => card.get('form').trigger('submit')
const showScript = (card: ReturnType<typeof mountCard>) => card.findAll('button').find(b => b.text() === 'Show as script')!

describe('HttpOverrideCard', () => {
  beforeEach(async () => {
    const api = await loadHttpDashboard()
    apps = api.apps
    HttpOverrideCard = (await import('./HttpOverrideCard.vue')).default
    setMode = (await import('@/composables/dashboard')).useDashboard().setMode
    fetchStub.mockReset()
    vi.stubGlobal('fetch', fetchStub)
  })

  afterEach(resetDashboard)

  describe('open and closed', () => {
    it('is one line with the heading Override while no override is active', () => {
      const card = mountCard(withoutOverride())

      expect(card.get('h2').text()).toBe('Override')
      expect(toggle(card).attributes('aria-expanded')).toBe('false')
      expect(card.find('form').exists()).toBe(false)
      expect(card.find('[data-testid="override-active"]').exists()).toBe(false)
    })

    it('opens with its heading and closes again', async () => {
      const card = mountCard(withoutOverride())

      await toggle(card).trigger('click')
      expect(toggle(card).attributes('aria-expanded')).toBe('true')
      expect(card.find('form').exists()).toBe(true)

      await toggle(card).trigger('click')
      expect(card.find('form').exists()).toBe(false)
    })

    it('is open while an override is active', () => {
      const card = mountCard()

      expect(toggle(card).attributes('aria-expanded')).toBe('true')
      expect(card.find('form').exists()).toBe(true)
    })

    it('opens when a live update brings an override', async () => {
      const card = mountCard(withoutOverride())

      await card.setProps({ operation: mockOperation() })

      expect(card.find('form').exists()).toBe(true)
    })

    it('keeps an open form with what is typed when a live update arrives', async () => {
      const card = await mountOpen(withoutOverride())
      await delay(card).setValue('42')

      await card.setProps({ operation: { ...withoutOverride() } })

      expect(card.find('form').exists()).toBe(true)
      expect((delay(card).element as HTMLInputElement).value).toBe('42')
    })

    it('does not name the live override in the line, the badge on the method does', () => {
      expect(mountCard(withoutOverride()).get('section').text()).toBe('Override')
    })
  })

  it('lists the responses of the spec as status', async () => {
    const card = await mountOpen(withoutOverride())

    const options = select(card).findAll('option').map(o => o.text())
    expect(options).toEqual(['no change', '200 OK', '400 Bad Request', 'default'])
  })

  it('shows the code field only for default and ranges', async () => {
    const card = await mountOpen(withoutOverride())
    expect(card.find('#override-code').exists()).toBe(false)

    await select(card).setValue('400')
    expect(card.find('#override-code').exists()).toBe(false)

    await select(card).setValue('default')
    expect(card.find('#override-code').exists()).toBe(true)
  })

  it('shows the code field for a range', async () => {
    const operation = { ...withoutOverride(), responses: [{ statusCode: '4XX' }] } as unknown as HttpOperation
    const card = await mountOpen(operation)

    await select(card).setValue('4XX')
    await card.get('#override-code').setValue('503')

    expect(text(card.get('.invalid-feedback').element)).toBe('The code must be between 400 and 499')
    expect(apply(card).attributes('disabled')).toBeDefined()

    await card.get('#override-code').setValue('418')
    expect(card.find('.invalid-feedback').exists()).toBe(false)
    expect(apply(card).attributes('disabled')).toBeUndefined()
  })

  it('disables Apply while nothing is set or the form is invalid', async () => {
    const card = await mountOpen(withoutOverride())
    expect(apply(card).attributes('disabled')).toBeDefined()

    await select(card).setValue('default')
    expect(text(card.get('.invalid-feedback').element)).toBe('Enter a status code')
    expect(apply(card).attributes('disabled')).toBeDefined()

    await card.get('#override-code').setValue('503')
    expect(apply(card).attributes('disabled')).toBeUndefined()

    await delay(card).setValue('-5')
    expect(text(card.get('.invalid-feedback').element)).toBe('The delay must be a whole number of milliseconds, 0 or more')
    expect(apply(card).attributes('disabled')).toBeDefined()
  })

  it('PUTs the override of the form and reports the change', async () => {
    answer(200, { method: 'post', path })
    const card = await mountOpen(withoutOverride())

    await select(card).setValue('default')
    await card.get('#override-code').setValue('503')
    await delay(card).setValue('2000')
    await submit(card)
    await flushPromises()

    const [url, init] = fetchStub.mock.calls[0]!
    expect(url).toBe(`/api/services/http/Swagger%20Petstore/override?method=post&path=${encodeURIComponent(path)}`)
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body)).toEqual({ statusCode: 503, delay: 2000 })
    expect(card.emitted('changed')).toHaveLength(1)
  })

  it('sends a delay alone', async () => {
    answer(200, {})
    const card = await mountOpen(withoutOverride())

    await delay(card).setValue('300')
    await submit(card)
    await flushPromises()

    expect(JSON.parse(fetchStub.mock.calls[0]![1].body)).toEqual({ delay: 300 })
  })

  it('shows the message of a rejected override', async () => {
    answer(400, { message: 'status code 400 is not defined for POST /pet' })
    const card = await mountOpen(withoutOverride())

    await select(card).setValue('400')
    await submit(card)
    await flushPromises()

    expect(text(card.get('[role="alert"]').element)).toBe('status code 400 is not defined for POST /pet')
    expect(card.emitted('changed')).toBeUndefined()
  })

  it('shows the active override filled into the form', async () => {
    const card = await mountOpen()

    const since = dayjs('2023-02-14T10:30:00+01:00').format('HH:mm')
    expect(text(card.get('[data-testid="override-active"]').element)).toBe(`Active since ${since} · applies after all handlers`)
    expect((select(card).element as HTMLSelectElement).value).toBe('default')
    expect((card.get('#override-code').element as HTMLInputElement).value).toBe('503')
    expect((delay(card).element as HTMLInputElement).value).toBe('2000')
    expect(remove(card).attributes('disabled')).toBeUndefined()
  })

  it('shows no active state without an override', async () => {
    const card = await mountOpen(withoutOverride())

    expect(card.find('[data-testid="override-active"]').exists()).toBe(false)
    expect(remove(card).attributes('disabled')).toBeDefined()
  })

  it('maps an exact code of the active override to its response', async () => {
    const card = await mountOpen({ ...mockOperation(), override: { statusCode: 400, since: '2023-02-14T10:30:00+01:00' } })

    expect((select(card).element as HTMLSelectElement).value).toBe('400')
    expect(card.find('#override-code').exists()).toBe(false)
  })

  it('fills the form again when the override changes', async () => {
    const card = await mountOpen(withoutOverride())

    await card.setProps({ operation: { ...mockOperation(), override: { delay: 700, since: '2023-02-14T10:30:00+01:00' } } })

    expect((delay(card).element as HTMLInputElement).value).toBe('700')
  })

  it('keeps what is typed when the same override is loaded again', async () => {
    const card = await mountOpen()
    await delay(card).setValue('42')

    await card.setProps({ operation: { ...mockOperation() } })

    expect((delay(card).element as HTMLInputElement).value).toBe('42')
  })

  it('DELETEs the override on Remove', async () => {
    answer(204)
    const card = await mountOpen()

    await remove(card).trigger('click')
    await flushPromises()

    const [url, init] = fetchStub.mock.calls[0]!
    expect(url).toBe(`/api/services/http/Swagger%20Petstore/override?method=post&path=${encodeURIComponent(path)}`)
    expect(init.method).toBe('DELETE')
    expect(card.emitted('changed')).toHaveLength(1)
  })

  it('shows the script of the current form values, also before Apply', async () => {
    const card = await mountOpen(withoutOverride())
    await select(card).setValue('200')
    await delay(card).setValue('1500')
    // Bootstrap moves the modal to the body and ends its animation with a timer; waiting for
    // shown.bs.modal keeps that timer from firing after jsdom is torn down
    const modal = card.get('#override-script').element
    const shown = new Promise(resolve => modal.addEventListener('shown.bs.modal', resolve, { once: true }))

    await showScript(card).trigger('click')

    const script = text(card.get('#override-script pre').element)!
    expect(script).toContain("app.api('Swagger Petstore').http()")
    expect(script).toContain(`.post('${path}', async (request, response) => {`)
    expect(script).toContain('await delay(1500)')
    expect(script).toContain('response.rebuild(200)')
    expect(fetchStub).not.toHaveBeenCalled()
    await shown
  })

  it('names the script file after the operation', async () => {
    const card = await mountOpen(withoutOverride())

    const dialog = card.findComponent({ name: 'HttpOverrideScriptDialog' })
    expect(dialog.props('filename')).toBe('override-post-Zorem-ipsum-dolor-sit-amet-consetetur-sadipscing-elitr-sed-diam-nonumy-eirmod.js')
  })

  it('disables all controls in the demo and says why', async () => {
    setMode('demo')
    const card = await mountOpen()

    expect(text(card.get('[data-testid="override-demo"]').element)).toBe('Overrides are not available in the demo.')
    expect(card.get('fieldset').attributes('disabled')).toBeDefined()
    expect(showScript(card).attributes('disabled')).toBeDefined()
  })
})
