import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed } from 'vue'

vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => computed(() => name) }))

import Actions from './Actions.vue'

const action = (tags: Record<string, string>): Action => ({ duration: 1, tags, logs: [], parameters: [] }) as Action

function mountActions(actions: Action[]) {
  return mount(Actions, {
    props: { actions },
    global: { stubs: { RouterLink: { template: '<a class="router-link"><slot /></a>' }, ActionParameters: true } },
  })
}

// the value of the tag `file` in the details of the action
const fileTag = (wrapper: ReturnType<typeof mountActions>, index: number) =>
  wrapper.findAll('.collapse')[index].findAll('tbody tr').find(tr => tr.find('td').exists() && tr.get('td').text() === 'file')!.findAll('td')[1]

const logged = (message: string) =>
  mountActions([{ ...action({ name: 'audit' }), logs: [{ level: 'log', message }] }]).get('.log')

describe('Actions', () => {
  it('shows the file of a playground script with its URL and a badge', () => {
    const wrapper = mountActions([action({ name: 'audit', file: 'playground:///audit.ts', fileKey: 'abc' })])

    expect(fileTag(wrapper, 0).text()).toBe('playground:/audit.ts playground')
    expect(fileTag(wrapper, 0).find('a.router-link .badge').exists()).toBe(true)
  })

  it('marks a playground script without a config too', () => {
    const wrapper = mountActions([action({ name: 'audit', file: 'playground:///audit.ts' })])

    expect(fileTag(wrapper, 0).text()).toBe('playground:/audit.ts playground')
  })

  it('shows the file of another script as it is', () => {
    const wrapper = mountActions([action({ name: 'cors', file: 'examples/mokapi/cors.js', fileKey: 'abc' })])

    expect(fileTag(wrapper, 0).text()).toBe('examples/mokapi/cors.js')
    expect(fileTag(wrapper, 0).find('.badge').exists()).toBe(false)
  })

  it('shows markup in a log message as text', () => {
    const log = logged('<img src=x onerror=alert(1)>')

    expect(log.find('img').exists()).toBe(false)
    expect(log.text()).toBe('<img src=x onerror=alert(1)>')
  })

  it('does not let a quote in a URL add an attribute to an element of the log', () => {
    const log = logged('see http://x.y/"onmouseover="alert(1)')

    expect(log.find('[onmouseover]').exists()).toBe(false)
    expect(log.text()).toBe('see http://x.y/"onmouseover="alert(1)')
  })

  it('links the URLs of a log message and keeps the text around them', () => {
    const message = 'GET http://a.example/x, then https://b.example/y?q=1&r=2 or see https://c.example/docs.'

    const log = logged(message)

    expect(log.findAll('a').map(a => [a.text(), a.attributes('href'), a.attributes('rel')])).toEqual(
      ['http://a.example/x', 'https://b.example/y?q=1&r=2', 'https://c.example/docs'].map(url => [url, url, 'noopener']))
    expect(log.text()).toBe(message)
  })
})
