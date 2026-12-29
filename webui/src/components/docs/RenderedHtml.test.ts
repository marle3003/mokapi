import { afterEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, defineComponent, h, nextTick, ref, type App } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { mount } from '@vue/test-utils'
import RenderedHtml from './RenderedHtml'

// blanks inside of the tag and a line break between the tags: the browser serializes this
// differently than the string, like the output of the Markdown renderer
const markdown = '<div  class="carousel" ><div class="item  active" >one</div>\n<div class="item">two</div></div>'

describe('RenderedHtml', () => {
  it('renders the html inside of a div that takes the attributes of the parent', () => {
    const wrapper = mount(RenderedHtml, { props: { html: '<h1>Title</h1><p>Text</p>' }, attrs: { class: 'content' } })

    expect(wrapper.element.tagName).toBe('DIV')
    expect(wrapper.classes()).toEqual(['content'])
    expect(wrapper.html()).toBe('<div class="content">\n  <h1>Title</h1>\n  <p>Text</p>\n</div>')
  })

  it('renders a new html when it changes', async () => {
    const wrapper = mount(RenderedHtml, { props: { html: '<p>first</p>' } })

    await wrapper.setProps({ html: '<p>second</p>' })

    expect(wrapper.element.innerHTML).toBe('<p>second</p>')
  })

  it('forwards the listeners of the parent', async () => {
    const onClick = vi.fn()
    const wrapper = mount(RenderedHtml, { props: { html: '<button>go</button>' }, attrs: { onClick } })

    await wrapper.find('button').trigger('click')

    expect(onClick).toHaveBeenCalledOnce()
  })

  describe('hydration', () => {
    let app: App | undefined
    afterEach(() => {
      app?.unmount()
      app = undefined
      document.body.innerHTML = ''
    })

    async function hydrate(html: ReturnType<typeof ref<string>>, onClick = vi.fn()) {
      const root = defineComponent(() => () => h(RenderedHtml, { html: html.value!, class: 'content', onClick }))
      const container = document.createElement('div')
      document.body.append(container)
      container.innerHTML = await renderToString(createSSRApp(root))
      const content = container.querySelector('.content')!
      expect(content.innerHTML).not.toBe(markdown) // the browser serializes it differently
      const slide = content.querySelector('.item')!
      slide.classList.add('selected') // what the reader did before the app started

      app = createSSRApp(root)
      app.mount(container)
      return { container, content, slide, onClick }
    }

    it('keeps the nodes of the server html although its serialization differs from the string', async () => {
      const { container, content, slide } = await hydrate(ref(markdown))

      expect(container.querySelector('.content')).toBe(content)
      expect(content.querySelector('.item')).toBe(slide)
      expect(slide.classList.contains('selected')).toBe(true)
    })

    it('listens to clicks after hydration', async () => {
      const { slide, onClick } = await hydrate(ref(markdown))

      slide.dispatchEvent(new MouseEvent('click', { bubbles: true }))

      expect(onClick).toHaveBeenCalledOnce()
    })

    it('applies a change of the html after hydration', async () => {
      const html = ref(markdown)
      const { content, slide } = await hydrate(html)

      html.value = '<p>another page</p>'
      await nextTick()

      expect(content.innerHTML).toBe('<p>another page</p>')
      expect(content.contains(slide)).toBe(false)
    })
  })
})
