import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import LogMessage from './LogMessage.vue'

const shown = (message: string) => mount(LogMessage, { props: { message } })

describe('LogMessage', () => {
  it('links a message that is only a URL', () => {
    const message = shown('https://a.example/x')

    expect(message.findAll('a').map(a => a.attributes('href'))).toEqual(['https://a.example/x'])
    expect(message.element.textContent).toBe('https://a.example/x')
  })

  it('shows a message without a URL as it was logged, with entities and blanks', () => {
    const message = shown('  a &lt; b\n  <b>c</b>  ')

    expect(message.find('a').exists()).toBe(false)
    expect(message.element.textContent).toBe('  a &lt; b\n  <b>c</b>  ')
  })

  it('links an address that starts with www', () => {
    expect(shown('see www.example.com/docs for more').findAll('a').map(a => a.text())).toEqual(['www.example.com/docs'])
  })

  // Vue does not check the protocol of a href, only the pattern of the component does
  it.each(['javascript:alert(1)', 'data:text/html,<script>alert(1)</script>'])('does not link %s', (url) => {
    const message = shown(url)

    expect(message.find('a').exists()).toBe(false)
    expect(message.element.textContent).toBe(url)
  })

  it('shows nothing for an empty message', () => {
    const message = shown('')

    expect(message.element.children).toHaveLength(0)
    expect(message.element.textContent).toBe('')
  })
})
