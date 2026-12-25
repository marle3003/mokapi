import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { tableRows } from '@/test-support/dom-queries'
import Servers from './Servers.vue'

const servers = [
  { url: 'http://localhost:8080/v2', description: 'The **second** one' },
  { url: 'http://api.example.org', description: '' },
] as HttpServer[]

describe('http Servers', () => {
  it('lists the servers by URL with their description, a dash for none', () => {
    const wrapper = mount(Servers, { props: { servers } })

    expect(tableRows(wrapper.get('table').element)).toEqual([
      ['http://api.example.org', '-'],
      ['http://localhost:8080/v2', 'The second one'],
    ])
    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['Url', 'Description'])
  })

  it('lies flat on the background, the tab names the table', () => {
    const wrapper = mount(Servers, { props: { servers } })

    expect(wrapper.find('.card').exists()).toBe(false)
    expect(wrapper.find('h2').exists()).toBe(false)
    expect(wrapper.get('table').attributes('aria-label')).toBe('Servers')
    expect(wrapper.get('table').attributes('data-testid')).toBe('servers')
  })
})
