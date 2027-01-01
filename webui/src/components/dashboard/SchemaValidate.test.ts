import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive } from 'vue'
import type { Example, ExampleResult } from '@/types/dashboard'

// Like the backend: the handle is created when the dialog opens and stays empty until the answer
// arrives (`arrive` / `fail`), `next` is the reload after each use.
const backend = vi.hoisted(() => ({ handles: [] as unknown[], monitoredFetch: vi.fn() }))

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: { value: { getExample: () => backend.handles[backend.handles.length - 1] } },
  }),
}))
vi.mock('@/composables/connection', () => ({ useConnection: () => ({ monitoredFetch: backend.monitoredFetch }) }))
vi.mock('@/plugins/ace-editor/ace-config', () => ({}))
// ace needs a real layout, the stub only shows the content the dialog hands over.
vi.mock('./SourceView.vue', () => ({
  default: defineComponent({
    props: ['source'],
    setup: (props) => () => h('pre', { class: 'content' }, props.source.preview?.content),
  }),
}))

import SchemaValidate from './SchemaValidate.vue'
import SourceView from './SourceView.vue'
import { tableRows } from '@/test-support/dom-queries'

// Like getExample(): `next` starts a reload that keeps the old data until the new answer arrives,
// a success ends an earlier error.
function newExample() {
  const handle: ExampleResult = reactive({
    data: [],
    error: null,
    isLoading: true,
    next: vi.fn(() => { handle.isLoading = true }),
  })
  backend.handles.push(handle)
  return {
    next: handle.next,
    arrive: (value: string, ...others: Example[]) => {
      handle.data = [{ contentType: 'application/json', value }, ...others]
      handle.error = null
      handle.isLoading = false
    },
    fail: (message: string) => {
      handle.error = message
      handle.data = []
      handle.isLoading = false
    },
  }
}

interface Settle { resolve: (value: unknown) => void, reject: (error: Error) => void }

describe('SchemaValidate', () => {
  let wrapper: VueWrapper

  function openDialog() {
    document.querySelector('.modal')!.dispatchEvent(new Event('show.bs.modal'))
  }
  function clickExample() {
    const button = [...document.querySelectorAll('.modal-footer button')].find((b) => b.textContent === 'Example')
    ;(button as HTMLButtonElement).click()
    return nextTick()
  }
  // Bootstrap fires `hidden` only after the animation
  function startClosingDialog() {
    document.querySelector('.modal')!.dispatchEvent(new Event('hide.bs.modal'))
  }
  const content = () => document.querySelector('.content')!.textContent
  const errors = () => document.querySelector('.errors')?.textContent
  const status = () => document.querySelector('.modal-footer [role=status]')!.textContent

  beforeEach(() => {
    backend.handles.length = 0
    wrapper = mount(SchemaValidate, {
      attachTo: document.body,
      props: {
        schema: { format: 'application/json', schema: { type: 'object', items: undefined, deprecated: false } },
        source: { preview: { content: '', contentType: 'application/json' } },
      },
    })
  })
  afterEach(() => {
    wrapper.unmount()
  })

  it('inserts the example if it is already loaded', async () => {
    const example = newExample()
    openDialog()
    example.arrive('{"foo":1}')
    await nextTick()

    await clickExample()

    expect(content()).toBe('{"foo":1}')
  })

  it('inserts the example when it arrives after a click while it was loading', async () => {
    const example = newExample()
    openDialog()

    await clickExample()
    example.arrive('{"foo":1}')
    await nextTick()

    expect(content()).toBe('{"foo":1}')
  })

  it('shows an error that arrives after a click while the example was loading', async () => {
    const example = newExample()
    openDialog()

    await clickExample()
    example.fail('cannot generate example')
    await nextTick()

    expect(errors()).toBe('cannot generate example')
  })

  it('does not insert an example that arrives while the dialog is closing', async () => {
    const example = newExample()
    openDialog()

    await clickExample()
    startClosingDialog()
    example.arrive('{"foo":1}')
    await nextTick()

    expect(content()).toBe('')
  })

  it('discards a click during the closing animation', async () => {
    newExample()
    openDialog()
    startClosingDialog()
    await clickExample()
    document.querySelector('.modal')!.dispatchEvent(new Event('hidden.bs.modal'))
    await nextTick()

    expect(status()).not.toContain('Loading example...')
  })

  it('inserts the example of one content type and shows the error of the other', async () => {
    const example = newExample()
    await wrapper.setProps({
      source: {
        preview: { content: '', contentType: 'application/json' },
        binary: { content: 'old', contentType: 'avro/binary' },
      },
    })
    openDialog()
    example.arrive('{"foo":1}', { contentType: 'avro/binary', value: '', error: 'cannot encode' })
    await nextTick()

    await clickExample()

    expect(content()).toBe('{"foo":1}')
    expect(wrapper.getComponent(SourceView).props('source').binary?.content).toBe('old')
    expect(errors()).toBe('cannot encode')
  })

  it('does not replace what the user entered after the click', async () => {
    const example = newExample()
    openDialog()

    await clickExample()
    wrapper.getComponent(SourceView).vm.$emit('update', { content: 'my data', type: 'preview' })
    example.arrive('{"foo":1}')
    await nextTick()

    expect(content()).toBe('my data')
  })

  it('inserts the example once, also after two clicks and while the next one loads', async () => {
    const example = newExample()
    openDialog()

    await clickExample()
    await clickExample()
    example.arrive('{"foo":1}')
    await nextTick()
    example.arrive('{"foo":2}')
    await nextTick()

    expect(content()).toBe('{"foo":1}')
    expect(example.next).toHaveBeenCalledTimes(1)
  })

  it('serves a click that waits for an example which is replaced because the schema changed', async () => {
    newExample()
    openDialog()
    await clickExample()

    const replacement = newExample()
    await wrapper.setProps({ schema: { format: 'application/json', schema: { type: 'array', items: undefined, deprecated: false } } })
    replacement.arrive('{"bar":1}')
    await nextTick()

    expect(content()).toBe('{"bar":1}')
    expect(replacement.next).toHaveBeenCalledTimes(1)
  })

  describe('while an example is loading', () => {
    it('shows that a click waits for the example', async () => {
      newExample()
      openDialog()

      await clickExample()

      expect(status()).toContain('Loading example...')
    })

    it.each([
      ['the example arrives', (example: ReturnType<typeof newExample>) => example.arrive('{"foo":1}')],
      ['the error arrives', (example: ReturnType<typeof newExample>) => example.fail('cannot generate example')],
      ['the dialog closes', () => startClosingDialog()],
      ['the user types', () => wrapper.getComponent(SourceView).vm.$emit('update', { content: 'my data', type: 'preview' })],
    ])('stops showing it when %s', async (_, event) => {
      const example = newExample()
      openDialog()
      await clickExample()

      event(example)
      await nextTick()

      expect(status()).not.toContain('Loading example...')
    })

    it('shows nothing without a click', async () => {
      newExample()
      openDialog()
      await nextTick()

      expect(status()).not.toContain('Loading example...')
    })
  })

  describe('after an error', () => {
    it('requests a new example with the next click', async () => {
      const example = newExample()
      openDialog()
      example.fail('cannot generate example')
      await nextTick()

      await clickExample()

      expect(errors()).toBe('cannot generate example')
      expect(example.next).toHaveBeenCalledTimes(1)
    })

    it('inserts the new example and removes the error', async () => {
      const example = newExample()
      openDialog()
      example.fail('cannot generate example')
      await nextTick()
      await clickExample()

      example.arrive('{"foo":1}')
      await nextTick()
      await clickExample()

      expect(content()).toBe('{"foo":1}')
      expect(errors()).toBeUndefined()
    })

    it('does not show the old error while the click waits for the new example', async () => {
      const example = newExample()
      openDialog()
      example.fail('cannot generate example')
      await nextTick()
      await clickExample()

      await clickExample()

      expect(errors()).toBeUndefined()
      expect(status()).toContain('Loading example...')
    })
  })

  describe('while the next example is loading', () => {
    it('does not insert the old example again', async () => {
      const example = newExample()
      openDialog()
      example.arrive('{"foo":1}')
      await nextTick()
      await clickExample()
      wrapper.getComponent(SourceView).vm.$emit('update', { content: 'my data', type: 'preview' })
      await nextTick()

      await clickExample()

      expect(content()).toBe('my data')
      expect(status()).toContain('Loading example...')
    })

    it('inserts the new example when it arrives', async () => {
      const example = newExample()
      openDialog()
      example.arrive('{"foo":1}')
      await nextTick()
      await clickExample()
      await clickExample()

      example.arrive('{"foo":2}')
      await nextTick()

      expect(content()).toBe('{"foo":2}')
    })
  })

  describe('after a validation', () => {
    const violations = [{ path: '/name', keyword: 'type', message: 'expected string' }]
    const answer = (status: number, body: unknown, contentType = 'application/json') => ({
      status,
      ok: status < 400,
      headers: { get: () => contentType },
      json: async () => body,
      text: async () => String(body),
    })
    async function validate(response: ReturnType<typeof answer>) {
      backend.monitoredFetch.mockResolvedValue(response)
      clickValidate()
      await flushPromises()
    }
    function clickValidate() {
      const button = [...document.querySelectorAll('.modal-footer button')].find((b) => b.textContent === 'Validate')
      ;(button as HTMLButtonElement).click()
    }
    const results = [
      ['Failed', () => answer(400, violations), 'expected string'],
      ['Valid', () => answer(200, []), undefined],
    ] as const

    describe.each(results)('%s', (label, response, violation) => {
      async function validated() {
        const example = newExample()
        openDialog()
        example.arrive('{"foo":1}')
        await nextTick()
        await validate(response())
        expect(status()).toContain(label)
        return example
      }
      const alert = () => document.querySelector('.modal-body [role=alert]')?.textContent

      it('is removed by an inserted example', async () => {
        await validated()

        await clickExample()

        expect(status()).not.toContain(label)
        expect(alert()).toBeUndefined()
      })

      it('stays while the user edits', async () => {
        await validated()

        wrapper.getComponent(SourceView).vm.$emit('update', { content: 'my data', type: 'preview' })
        await nextTick()

        expect(status()).toContain(label)
        if (violation) expect(alert()).toContain(violation)
      })
    })

    it.each([
      ['answers', (done: Settle) => done.resolve(answer(400, violations))],
      ['fails', (done: Settle) => done.reject(new Error('network'))],
    ])('ignores a validation of the previous content that %s after an example was inserted', async (_, finish) => {
      const example = newExample()
      openDialog()
      example.arrive('{"foo":1}')
      await nextTick()
      let done!: Settle
      backend.monitoredFetch.mockReturnValue(new Promise((resolve, reject) => { done = { resolve, reject } }))
      clickValidate()
      await nextTick()
      expect(status()).toContain('Validating...')

      await clickExample()
      finish(done)
      await flushPromises()

      expect(status()!.trim()).toBe('')
      expect(document.querySelector('.modal-body [role=alert]')).toBeNull()
    })

    describe('the error result', () => {
      const alert = () => document.querySelector('.modal-body [role=alert]')!
      const title = () => alert().querySelector('strong')!.textContent
      const rows = () => tableRows(alert().querySelector('table')!)
      async function failWith(body: unknown) {
        newExample()
        openDialog()
        await validate(answer(400, body))
      }
      const markup = '<img src=x onerror=alert(1)>'
      const message = `value '${markup}' does not match one in the enumeration [open]`

      it.each([
        ['a message', [{ path: '/status', keyword: 'enum', message }]],
        ['a path', [{ path: `/${markup}`, keyword: 'type', message: 'expected string' }]],
        ['nested errors', [{ path: '', keyword: 'anyOf', message: 'does not match any schema', errors: [{ path: '', keyword: 'enum', message }] }]],
      ])('shows markup in %s as text', async (_, body) => {
        await failWith(body)

        expect(alert().querySelector('img')).toBeNull()
        expect(alert().textContent).toContain(markup)
      })

      it('shows the number of top-level violations and the table with nested ones', async () => {
        await failWith([
          { path: '/a', keyword: 'anyOf', message: 'first', errors: [{ path: '/a', keyword: 'type', message: 'second' }, { path: '/a', keyword: 'const', message: 'third' }] },
          { path: '/b', keyword: 'type', message: 'fourth' },
        ])

        expect(title()).toBe('2 validation errors')
        expect(rows().map(row => row[0])).toEqual(['/a', '/a', '/a', '/b'])
      })

      it('says "Validation failed" for an error without a path', async () => {
        await failWith([{ message: 'unexpected end of JSON input' }])

        expect(title()).toBe('Validation failed')
        expect(rows()).toEqual([['none', 'unexpected end of JSON input', '']])
      })

      it('can be scrolled with the keyboard', async () => {
        await failWith(violations)

        expect(alert().getAttribute('tabindex')).toBe('0')
      })

      it('shows a plain text answer as it is', async () => {
        newExample()
        openDialog()

        await validate(answer(400, `invalid schema ${markup}`, 'text/plain'))

        expect(alert().querySelector('img')).toBeNull()
        expect(alert().querySelector('table')).toBeNull()
        expect(errors()).toBe(`invalid schema ${markup}`)
        expect(status()).toContain('Failed')
      })
    })

    it('stays "Valid" if the example is an error', async () => {
      const example = newExample()
      openDialog()
      example.fail('cannot generate example')
      await validate(answer(200, []))

      await clickExample()

      expect(errors()).toBe('cannot generate example')
      expect(status()).toContain('Valid')
    })

    it('does not turn a failed request into "Valid" if the user types while a click waits', async () => {
      newExample()
      openDialog()
      await validate(answer(500, 'server error'))

      await clickExample()
      wrapper.getComponent(SourceView).vm.$emit('update', { content: 'my data', type: 'preview' })
      await nextTick()

      expect(status()).toContain('Failed')
      expect(errors()).toBe('server error')
    })

    it('stays if the example is an error, the content did not change', async () => {
      const example = newExample()
      openDialog()
      example.fail('cannot generate example')
      await nextTick()
      await validate(answer(400, violations))

      await clickExample()

      expect(errors()).toBe('cannot generate example')
      expect(status()).toContain('Failed')
    })
  })
})
