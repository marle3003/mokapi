import { defineComponent, h } from 'vue'

// The HTML of a Markdown page, as a div. This is a render function and not `v-html` on purpose:
// when Vue hydrates a `v-html` element it compares the HTML string with `innerHTML` of the
// element. The browser normalizes its `innerHTML` (blanks and line breaks inside of tags), so they
// never match and Vue replaces all children. A click the reader made before the app started (a
// carousel slide, a tab), the selection and the focus are lost. `innerHTML` as a plain prop is
// only set on hydration when the template compiler marked it as dynamic, which it can't do for a
// render function, so the prerendered nodes stay. A later change of `html` is still applied.
// Attributes and listeners of the parent (class, @click) fall through to the div.
export default defineComponent({
  name: 'RenderedHtml',
  props: {
    html: { type: String, required: true }
  },
  setup(props) {
    return () => h('div', { innerHTML: props.html })
  }
})
