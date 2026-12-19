import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick } from 'vue'

// ace needs a real layout, the stub only shows the theme it gets.
vi.mock('vue3-ace-editor', () => ({
  VAceEditor: defineComponent({
    props: ['theme'],
    setup: props => () => h('div', { class: 'editor', 'data-editor-theme': props.theme }),
  }),
}))
vi.mock('@/plugins/ace-editor/ace-config', () => ({}))
vi.mock('@/router', () => ({ useRoute: () => ({ hash: '' }), useRouter: () => ({}) }))

// The theme is shared state of the composable, so each test loads the view with a fresh one.
async function mountSourceView(source: object) {
  vi.resetModules()
  const SourceView = (await import('./SourceView.vue')).default
  const { useTheme } = await import('@/composables/theme')
  const wrapper = mount(SourceView, { props: { source: source as Source } })
  return { wrapper, toggleTheme: useTheme().toggleTheme }
}

describe('SourceView', () => {
  beforeEach(() => {
    document.documentElement.setAttribute('data-theme', 'dark')
    localStorage.clear()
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
})
