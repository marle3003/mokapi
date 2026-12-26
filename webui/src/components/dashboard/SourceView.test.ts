import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive } from 'vue'

// The editor ace would hand to `init`: it keeps what the gutter handlers of the view register and
// what they mark.
const ace = vi.hoisted(() => {
  const handlers: Record<string, (event: unknown) => void> = {}
  let markerId = 0
  const session = {
    addMarker: vi.fn(() => ++markerId),
    removeMarker: vi.fn(),
    clearAnnotations: vi.fn(),
    setAnnotations: vi.fn(),
  }
  const editor = {
    session,
    setOptions: vi.fn(),
    on: (name: string, handler: (event: unknown) => void) => { handlers[name] = handler },
    isRowFullyVisible: () => true,
    renderer: { once: vi.fn() },
    container: { querySelector: () => null },
  }
  return { handlers, session, editor }
})
const router = vi.hoisted(() => ({ replace: vi.fn() }))
const route = reactive({ hash: '', name: 'httpEndpoint', params: {}, query: {} as Record<string, string> })

// ace needs a real layout, the stub only shows the theme it gets and hands over the fake editor.
vi.mock('vue3-ace-editor', () => ({
  VAceEditor: defineComponent({
    props: ['theme'],
    emits: ['init'],
    setup: (props, { emit }) => {
      emit('init', ace.editor)
      return () => h('div', { class: 'editor', 'data-editor-theme': props.theme })
    },
  }),
}))
vi.mock('@/plugins/ace-editor/ace-config', () => ({}))
vi.mock('@/router', () => ({ useRoute: () => route, useRouter: () => router }))

// The theme is shared state of the composable, so each test loads the view with a fresh one.
const mounted: { unmount: () => void }[] = []

async function mountSourceView(source: object, props: object = {}) {
  vi.resetModules()
  const SourceView = (await import('./SourceView.vue')).default
  const { useTheme } = await import('@/composables/theme')
  const wrapper = mount(SourceView, { props: { source: source as Source, ...props } })
  mounted.push(wrapper)
  return { wrapper, toggleTheme: useTheme().toggleTheme }
}

describe('SourceView', () => {
  beforeEach(() => {
    document.documentElement.setAttribute('data-theme', 'dark')
    localStorage.clear()
    route.hash = ''
    route.query = {}
    router.replace.mockClear()
    ace.session.addMarker.mockClear()
    ace.session.removeMarker.mockClear()
  })

  afterEach(() => {
    // a view that stays mounted would follow the hash of the next test
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('switches the editor theme when the page theme changes', async () => {
    const { wrapper, toggleTheme } = await mountSourceView({ preview: { content: '{}', contentType: 'application/json' } })
    expect(wrapper.find('.editor').attributes('data-editor-theme')).toBe('mokapi-dark')

    toggleTheme()
    await nextTick()

    expect(wrapper.find('.editor').attributes('data-editor-theme')).toBe('mokapi-light')
  })

  it('switches the theme of the binary view when the page theme changes', async () => {
    const { wrapper, toggleTheme } = await mountSourceView({ binary: { content: 'AAAA', contentType: 'application/octet-stream' } })
    const binary = () => wrapper.find('section[aria-label="Binary"]')
    expect(binary().classes()).toContain('ace-mokapi-dark')

    toggleTheme()
    await nextTick()

    expect(binary().classes()).toContain('ace-mokapi-light')
  })
  describe('line numbers', () => {
    const json = { preview: { content: '{\n  "a": 1,\n  "b": 2\n}', contentType: 'application/json' } }
    const clickLine = (row: number, shiftKey = false) => ace.handlers.guttermousedown({ domEvent: { shiftKey }, getDocumentPosition: () => ({ row }) })
    const markedRows = () => (ace.session.addMarker.mock.calls as unknown as { start: { row: number }, end: { row: number } }[][]).map(([range]) => [range!.start.row, range!.end.row])

    it('writes the line into the URL and marks it, as links to a line', async () => {
      await mountSourceView(json)

      clickLine(2)

      expect(router.replace).toHaveBeenCalledWith(expect.objectContaining({ hash: '#L3' }))
      expect(markedRows()).toEqual([[2, 2]])
    })

    // the search shows files and request bodies: its text and its selection are in the query
    it('keeps the query of the address, a page that holds its state in it keeps it', async () => {
      route.query = { q: 'pet', selected: 'config:1' }
      await mountSourceView(json)

      clickLine(2)

      expect(router.replace).toHaveBeenCalledWith(expect.objectContaining({ hash: '#L3', query: { q: 'pet', selected: 'config:1' } }))
    })

    it('marks the line from the URL', async () => {
      route.hash = '#L2'

      await mountSourceView(json)

      expect(markedRows()).toEqual([[1, 1]])
    })

    describe('without line links', () => {
      it('marks the line in its own editor without a URL', async () => {
        await mountSourceView(json, { lineLinks: false })

        clickLine(2)

        expect(markedRows()).toEqual([[2, 2]])
        expect(router.replace).not.toHaveBeenCalled()
      })

      it('removes the mark with a second click on the marked line', async () => {
        await mountSourceView(json, { lineLinks: false })
        clickLine(2)

        clickLine(2)

        expect(ace.session.removeMarker).toHaveBeenCalledTimes(1)
        expect(markedRows()).toEqual([[2, 2]])
      })

      it('moves the mark to another line', async () => {
        await mountSourceView(json, { lineLinks: false })
        clickLine(1)

        clickLine(2)

        expect(markedRows()).toEqual([[1, 1], [2, 2]])
        expect(ace.session.removeMarker).toHaveBeenCalledTimes(1)
      })

      it('marks a range with Shift', async () => {
        await mountSourceView(json, { lineLinks: false })
        clickLine(1)

        clickLine(3, true)

        expect(markedRows()).toEqual([[1, 1], [1, 3]])
      })

      it('ignores the line of the URL', async () => {
        route.hash = '#L2'

        await mountSourceView(json, { lineLinks: false })

        expect(ace.session.addMarker).not.toHaveBeenCalled()
      })

      it('ignores a later change of the line of the URL', async () => {
        await mountSourceView(json, { lineLinks: false })

        route.hash = '#L3'
        await nextTick()

        expect(ace.session.addMarker).not.toHaveBeenCalled()
      })
    })
  })
})
