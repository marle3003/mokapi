import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import FaqSection from './FaqSection.vue'

const items = [
  { question: 'Is it free?', answer: 'Yes, MIT licensed.' },
  { question: 'Does it need a JVM?', answer: 'No, it is a single binary.' },
]

describe('FaqSection', () => {
  it('renders every question as h3 followed by its answer', () => {
    const wrapper = mount(FaqSection, { props: { items } })

    expect(wrapper.findAll('h3').map((h) => h.text())).toEqual(['Is it free?', 'Does it need a JVM?'])
    expect(wrapper.findAll('p').map((p) => p.text())).toEqual(['Yes, MIT licensed.', 'No, it is a single binary.'])
  })

  it('writes no structured data', () => {
    mount(FaqSection, { props: { items }, attachTo: document.body })

    expect(document.querySelector('script[type="application/ld+json"]')).toBeNull()
  })
})
