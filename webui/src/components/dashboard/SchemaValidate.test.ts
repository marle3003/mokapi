import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive } from 'vue'
import type { ExampleResult } from '@/types/dashboard'

// Like the backend: the handle is created when the dialog opens and stays empty until the answer
// arrives (`arrive` / `fail`), `next` is the reload after each use.
const backend = vi.hoisted(() => ({ handles: [] as unknown[] }))

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({
    dashboard: { value: { getExample: () => backend.handles[backend.handles.length - 1] } },
  }),
}))
vi.mock('@/composables/connection', () => ({ useConnection: () => ({}) }))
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

function newExample() {
  const handle: ExampleResult = reactive({ data: [], error: null, next: vi.fn() })
  backend.handles.push(handle)
  return {
    next: handle.next,
    arrive: (value: string) => { handle.data = [{ contentType: 'application/json', value }] },
    fail: (message: string) => { handle.error = message },
  }
}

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
})
