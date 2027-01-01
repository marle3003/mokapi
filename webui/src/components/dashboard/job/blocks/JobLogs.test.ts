import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import JobLogs from './JobLogs.vue'

const logged = (message: string) =>
  mount(JobLogs, { props: { data: { logs: [{ level: 'log', message }] } as JobExecution } }).get('.run-logs span')

describe('JobLogs', () => {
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
