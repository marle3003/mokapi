import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, MB, size, store } from '@/test-support/system-dashboard-api'
import { text } from '@/test-support/dom-queries'
import ChangeSize from './ChangeSize.vue'

const mounted: VueWrapper[] = []

// Orders keeps 10 events of 1 MB, so 100 events would be 100 MB
const orders = () => [api('http', 'Orders', [store(MB, 10, 100)])]

type Props = Partial<InstanceType<typeof ChangeSize>['$props']>

function mountSize(props: Props = {}) {
  const wrapper = mount(ChangeSize, {
    props: { name: 'Orders', current: { ...size(100), streamSize: 1000, sizeFrom: { entry: 'api', key: 'event.store.Orders.size', source: 'file' } }, groups: orders(), apiType: 'http', ...props },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  const field = wrapper.get<HTMLInputElement>('input')
  const type = async (value: string) => { await field.setValue(value) }
  const result = () => text(wrapper.get('[role="status"]').element)
  const snippet = () => wrapper.get('pre').text()
  const form = (label: string) => wrapper.findAll('.btn-group button').find(button => button.text() === label)
  const forms = () => wrapper.findAll('.btn-group button').map(button => button.text())
  const explain = () => text(wrapper.get('.system-explain').element)
  const copy = () => wrapper.get('.system-snippet button')
  return { wrapper, field, type, result, snippet, form, forms, explain, copy }
}

const last = <T>(items: T[]) => items[items.length - 1]!

afterEach(() => {
  mounted.splice(0).forEach(w => w.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('ChangeSize', () => {
  describe('what applies now', () => {
    it.each([
      [{ entry: 'api', key: 'event.store.Orders.size', source: 'file' }, 'Now 100 from its own entry event.store.Orders.size, in the config file.'],
      [{ entry: 'default', key: 'event.store.default.size', source: 'env', name: 'MOKAPI_EVENT_STORE_DEFAULT_SIZE' }, 'Now 100 from the default entry event.store.default.size, set by the environment variable MOKAPI_EVENT_STORE_DEFAULT_SIZE.'],
      [{ entry: 'default', key: 'event.store.default.size', source: 'cli', name: '--event-store-default-size' }, 'Now 100 from the default entry event.store.default.size, set by the flag --event-store-default-size.'],
      [{ entry: 'api', key: 'event.store.Orders.size', source: 'arg' }, 'Now 100 from its own entry event.store.Orders.size, set by an argument.'],
      [{ entry: 'default', key: 'event.store.default.size' }, 'Now 100 from the default entry event.store.default.size.'],
      [{ entry: 'builtin' }, 'Now 100 (the built-in value).'],
    ] as const)('says where %j comes from', (sizeFrom, sentence) => {
      const { explain } = mountSize({ current: { ...size(100), sizeFrom }, apiType: 'ldap' })

      expect(explain()).toContain(sentence)
    })

    it('writes the size with a separator', () => {
      const { explain } = mountSize({ current: { ...size(10000), sizeFrom: { entry: 'builtin' } } })

      expect(explain()).toContain('Now 10,000 (the built-in value).')
    })
  })

  describe('what the size applies to', () => {
    const groupsOf = (type: string, kind: EventStoreUsage['kind'], count: number) => [api(type, 'X', Array.from({ length: count }, (_, i) => store(1, 1, 100, kind, `/${i}`)))]

    it('is the path and the webhook of an HTTP API, counted without the stream and without the events that have no path', () => {
      const groups = [api('http', 'Orders', [store(1, 1, 100, 'path', '/a'), store(1, 1, 100, 'path', '/b'), store(1, 1, 100, 'webhook', 'hook'), store(1, 1, 1000, 'stream', '/a'), store(1, 1, 100, 'none', undefined)])]

      const { explain } = mountSize({ groups })

      expect(explain()).toContain('The size applies per path and webhook, so Orders keeps up to 100 events for each of its 3 paths and webhooks.')
    })

    it('says one path or webhook in the singular', () => {
      expect(mountSize({ groups: groupsOf('http', 'path', 1) }).explain()).toContain('for its 1 path or webhook.')
    })

    it.each([['kafka', 'topic'], ['mqtt', 'topic']])('is the topic of a %s API', (type) => {
      const { explain } = mountSize({ apiType: type, name: 'Orders', groups: groupsOf(type, 'topic', 2) })

      expect(explain()).toContain('The size applies per topic, so Orders keeps up to 100 events for each of its 2 topics.')
    })

    it('is the channel of a WebSocket API', () => {
      const { explain } = mountSize({ apiType: 'websocket', groups: groupsOf('websocket', 'channel', 1) })

      expect(explain()).toContain('The size applies per channel, so Orders keeps up to 100 events for its 1 channel.')
    })

    it('is only the number of events for a protocol with one store (LDAP)', () => {
      const { explain } = mountSize({ apiType: 'ldap', current: size(100) })

      expect(explain()).toContain('The size is the number of events that are kept.')
    })

    it('says about a mail server that the size only applies to its log, and that the mails have a limit of their own', () => {
      const { wrapper, explain } = mountSize({ apiType: 'mail', current: size(50) })

      expect(explain()).toContain('The size is the number of events that are kept.')
      expect(text(wrapper.findAll('.system-explain')[1].element)).toBe('The size only applies to the log of the mail server. The stored mails are limited by maxInboxMails.')
    })

    it('explains the stream size of an HTTP API, and only where there is one', () => {
      expect(mountSize({ current: { ...size(100), streamSize: 1000 } }).explain()).toContain('Stream messages have their own maximum, streamSize: 1,000 per HTTP path.')
      expect(mountSize({ apiType: 'kafka', current: size(100), groups: groupsOf('kafka', 'topic', 1) }).explain()).not.toContain('streamSize')
    })

    it('is every store without an entry of its own for the default size', () => {
      const { explain, wrapper } = mountSize({ name: 'default', apiType: undefined, defaultApis: 5, current: { ...size(500), streamSize: 1000, sizeFrom: { entry: 'builtin' } } })

      expect(explain()).toContain('It applies to every store without an entry of its own: 5 APIs, the jobs, the logs and the outgoing HTTP requests.')
      expect(explain()).toContain('streamSize')
      expect(wrapper.text()).not.toContain('The size applies per')
    })

    it('says one API in the singular and none as 0 APIs', () => {
      expect(mountSize({ name: 'default', apiType: undefined, defaultApis: 1 }).explain()).toContain(': 1 API,')
      expect(mountSize({ name: 'default', apiType: undefined }).explain()).toContain(': 0 APIs,')
    })

    it('says that the entry also applies to an API of another protocol with the same name, one or several', () => {
      expect(text(last(mountSize({ alsoApplies: ['kafka'] }).wrapper.findAll('.system-explain')).element)).toBe('The entry also applies to the Kafka API with this name.')
      expect(text(last(mountSize({ alsoApplies: ['kafka', 'mqtt'] }).wrapper.findAll('.system-explain')).element)).toBe('The entry also applies to the Kafka and MQTT APIs with this name.')
      expect(mountSize({ alsoApplies: [] }).wrapper.text()).not.toContain('also applies')
    })
  })

  describe('the new size', () => {
    it('starts with a tenth of the current size, and at least 1', () => {
      expect(mountSize().field.element.value).toBe('10')
      expect(mountSize({ current: size(3) }).field.element.value).toBe('1')
      expect(mountSize({ current: size(1) }).field.element.value).toBe('1')
    })

    it('shows the estimate at once, the new size as a minimum when full', async () => {
      const { type, result } = mountSize()
      expect(result()).toBe('100 → 10: at least ≈ 100 MB → ≈ 10 MB when full')

      await type('20')
      expect(result()).toBe('100 → 20: at least ≈ 100 MB → ≈ 20 MB when full')

      await type('1000')
      expect(result()).toBe('100 → 1,000: at least ≈ 100 MB → ≈ 1000 MB when full')
    })

    it('leaves the messages of a stream as they are', async () => {
      const groups = [api('http', 'Orders', [store(MB, 10, 100), store(MB, 10, 1000, 'stream', '/s')])]
      const { type, result } = mountSize({ groups })

      await type('20')

      expect(result()).toBe('100 → 20: at least ≈ 1.1 GB → ≈ 1020 MB when full')
    })

    it('says that there is no estimate for an API without events', () => {
      const { result } = mountSize({ groups: [api('http', 'Orders', [store(0, 0, 100)])] })

      expect(result()).toBe('No events yet, so there is no estimate.')
    })

    it.each([
      ['', 'Enter the number of events to keep.'],
      ['  ', 'Enter the number of events to keep.'],
      ['abc', 'The size is a whole number of events, such as 100.'],
      ['1.5', 'The size is a whole number of events, such as 100.'],
      ['0', 'The size is 1 or more.'],
      ['-1', 'The size is 1 or more.'],
    ])('says what is wrong with "%s"', async (input, reason) => {
      const { type, result, field } = mountSize()

      await type(input)

      expect(result()).toBe(reason)
      expect(field.attributes('aria-invalid')).toBe('true')
      expect(field.classes()).toContain('is-invalid')
    })

    it('is valid again with a good number, and the field names its result', async () => {
      const { type, field, wrapper } = mountSize()
      await type('x')

      await type('5')

      expect(field.attributes('aria-invalid')).toBe('false')
      expect(field.attributes('aria-describedby')).toBe(wrapper.get('[role="status"]').attributes('id'))
      expect(wrapper.get('label').text()).toBe('New size')
      expect(wrapper.get('label').attributes('for')).toBe(field.attributes('id'))
    })

    it('tells what was entered to the view, which keeps it, and shows it again', async () => {
      const { wrapper, type, field } = mountSize()
      await type('25')

      expect(wrapper.emitted('update:modelValue')).toEqual([['25']])

      await wrapper.setProps({ modelValue: '40' })
      expect(field.element.value).toBe('40')
    })

    it('keeps what was entered while the size changes under it, the preset follows only without an entry', async () => {
      const { wrapper, field } = mountSize()
      await wrapper.setProps({ current: size(200) })
      expect(field.element.value).toBe('20')

      await wrapper.setProps({ modelValue: '7' })
      await wrapper.setProps({ current: size(300) })
      expect(field.element.value).toBe('7')
    })

    it('focuses the field and selects its text, for the button of the warning', async () => {
      const { wrapper, field } = mountSize()

      ;(wrapper.vm as unknown as { focus(): void }).focus()

      expect(document.activeElement).toBe(field.element)
      expect(field.element.selectionStart).toBe(0)
      expect(field.element.selectionEnd).toBe(2)
    })
  })

  describe('the snippets', () => {
    it('start with the config file and have the name and the entered size', async () => {
      const { type, snippet, forms } = mountSize({ name: 'Swagger Petstore' })
      await type('20')

      expect(forms()).toEqual(['Config file', 'CLI', 'Environment'])
      expect(snippet()).toBe('event:\n  store:\n    Swagger Petstore:\n      size: 20')
    })

    it('have the form of the shorthand for a name with a space, and tell that it takes one entry only', async () => {
      const { type, form, snippet, wrapper } = mountSize({ name: 'Swagger Petstore' })
      await type('20')

      await form('CLI')!.trigger('click')
      expect(snippet()).toBe(`--event-store 'Swagger Petstore={"size": 20}'`)
      expect(text(wrapper.get('.system-change-size').element)).toContain('This form takes one entry only, a second one replaces the first. Use the config file for more than one API.')

      await form('Environment')!.trigger('click')
      expect(snippet()).toBe(`MOKAPI_EVENT_STORE='Swagger Petstore={"size": 20}'`)
    })

    it('have the flag and the variable of a name of lowercase letters, that take more than one entry', async () => {
      const { type, form, snippet, wrapper } = mountSize({ name: 'petstore' })
      await type('20')

      await form('CLI')!.trigger('click')
      expect(snippet()).toBe('--event-store-petstore-size 20')
      expect(text(wrapper.get('.system-change-size').element)).not.toContain('one entry only')
      await form('Environment')!.trigger('click')
      expect(snippet()).toBe('MOKAPI_EVENT_STORE_PETSTORE_SIZE=20')
    })

    it('are the ones of the default size for it', async () => {
      const { type, form, snippet } = mountSize({ name: 'default', apiType: undefined })
      await type('20')

      expect(snippet()).toBe('event:\n  store:\n    default:\n      size: 20')
      await form('Environment')!.trigger('click')
      expect(snippet()).toBe('MOKAPI_EVENT_STORE_DEFAULT_SIZE=20')
    })

    it('leave out the forms that do not work for the name, with the reason, and show the config file', async () => {
      const { forms, snippet, wrapper, type } = mountSize({ name: 'a=b' })
      await type('20')

      expect(forms()).toEqual(['Config file'])
      expect(snippet()).toBe('event:\n  store:\n    "a=b":\n      size: 20')
      const notes = wrapper.findAll('.system-note').map(note => text(note.element))
      expect(notes).toContain('CLI is not offered for this name. The shorthand --event-store splits at =.')
      expect(notes).toContain('Environment is not offered for this name. The shorthand MOKAPI_EVENT_STORE splits at =.')
    })

    it('go back to the config file when the name changes to one that has no such form', async () => {
      const { wrapper, form, snippet } = mountSize({ name: 'petstore' })
      await form('CLI')!.trigger('click')

      await wrapper.setProps({ name: 'a=b' })

      expect(snippet()).toContain('"a=b"')
    })

    it('keep the current size while the entered one is invalid', async () => {
      const { type, snippet } = mountSize({ name: 'Orders' })
      await type('x')

      expect(snippet()).toBe('event:\n  store:\n    Orders:\n      size: 100')
    })

    it('say that Mokapi has to be restarted', () => {
      expect(text(mountSize().wrapper.get('.system-change-size').element)).toContain('Restart Mokapi to apply the size.')
    })

    it('mark the form that is shown, for a screen reader as well', async () => {
      const { form } = mountSize({ name: 'petstore' })
      expect(form('Config file')!.attributes('aria-pressed')).toBe('true')

      await form('CLI')!.trigger('click')

      expect(form('CLI')!.attributes('aria-pressed')).toBe('true')
      expect(form('Config file')!.attributes('aria-pressed')).toBe('false')
      expect(form('CLI')!.classes()).toContain('active')
      expect(form('Config file')!.classes()).not.toContain('active')
    })

    it('keep the lines of the config file as they are, they scroll sideways and take the keyboard, the other forms wrap', async () => {
      const { wrapper, form } = mountSize({ name: 'petstore' })
      const block = () => wrapper.get('.system-snippet pre')

      expect(block().classes()).toContain('is-file')
      expect(block().attributes('tabindex')).toBe('0')

      await form('CLI')!.trigger('click')

      expect(block().classes()).not.toContain('is-file')
      expect(block().attributes('tabindex')).toBeUndefined()
    })
  })

  describe('Copy', () => {
    const snippetText = 'event:\n  store:\n    Orders:\n      size: 10'

    it('puts the snippet on the clipboard and says so for a moment', async () => {
      vi.useFakeTimers()
      const writeText = vi.fn().mockResolvedValue(undefined)
      vi.stubGlobal('navigator', { clipboard: { writeText } })
      const { copy, wrapper } = mountSize()
      expect(copy().text()).toBe('Copy')

      await copy().trigger('click')
      await flushPromises()

      expect(writeText).toHaveBeenCalledWith(snippetText)
      expect(copy().text()).toBe('Copied')
      expect(wrapper.get('[aria-live="polite"]').text()).toBe('Copied to the clipboard')

      await vi.advanceTimersByTimeAsync(2000)
      expect(copy().text()).toBe('Copy')
    })

    it('copies the form that is shown', async () => {
      const writeText = vi.fn().mockResolvedValue(undefined)
      vi.stubGlobal('navigator', { clipboard: { writeText } })
      const { copy, form } = mountSize({ name: 'Swagger Petstore' })

      await form('CLI')!.trigger('click')
      await copy().trigger('click')

      expect(writeText).toHaveBeenCalledWith(`--event-store 'Swagger Petstore={"size": 10}'`)
    })

    it('selects the text and says so where the page has no clipboard (http in a pod)', async () => {
      vi.stubGlobal('navigator', { clipboard: undefined })
      const { copy, wrapper } = mountSize()

      await copy().trigger('click')
      await flushPromises()

      expect(copy().text()).toBe('Press Ctrl+C')
      expect(window.getSelection()!.toString()).toBe(snippetText)
      expect(wrapper.get('[aria-live="polite"]').text()).toBe('Selected. Press Ctrl+C, or Cmd+C on a Mac, to copy.')
    })

    it('selects the text as well if the browser refuses to write to the clipboard', async () => {
      vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockRejectedValue(new Error('denied')) } })
      const { copy } = mountSize()

      await copy().trigger('click')
      await flushPromises()

      expect(copy().text()).toBe('Press Ctrl+C')
      expect(window.getSelection()!.toString()).toBe(snippetText)
    })

    it('says Copy again when the snippet changes', async () => {
      vi.stubGlobal('navigator', { clipboard: undefined })
      const { copy, type } = mountSize()
      await copy().trigger('click')
      await flushPromises()

      await type('30')

      expect(copy().text()).toBe('Copy')
    })

    it('has a name that does not depend on its state for a screen reader: the text says Copy, and the live region the result', () => {
      const { copy } = mountSize()

      expect(copy().attributes('aria-label')).toBeUndefined()
      expect(copy().find('i').attributes('aria-hidden')).toBe('true')
    })
  })
})
