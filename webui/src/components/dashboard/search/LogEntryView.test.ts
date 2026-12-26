import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { text } from '@/test-support/dom-queries'
import LogEntryView from './LogEntryView.vue'

// A log entry of a script or of Mokapi as the search shows it: the whole text, the level and the time.

let wrapper: VueWrapper | undefined
afterEach(() => wrapper?.unmount())

const entry = (data: LogMessage, traits: Record<string, string> = {}): ServiceEvent =>
  ({ id: 'l1', time: '2026-02-13T10:00:00+01:00', traits: { type: 'log', ...traits }, data })

function view(event: ServiceEvent) {
  wrapper = mount(LogEntryView, { props: { event } })
  return wrapper.element as HTMLElement
}

describe('LogEntryView', () => {
  it('shows the whole text, which the title of the result cuts', () => {
    const message = `script examples/mokapi/pets.js failed: ReferenceError: foo is not defined\n    at handler (pets.js:12:3)`
    const el = view(entry({ level: 'error', message }, { name: 'Swagger Petstore', level: 'error' }))

    expect(el.querySelector('.log-entry-message')!.textContent).toBe(message)
  })

  it('shows the level as a word, the time and the service of a script', () => {
    const el = view(entry({ level: 'warn', message: 'deprecated' }, { name: 'Swagger Petstore' }))

    expect(text(el.querySelector('.badge'))).toBe('WARN')
    expect(el.querySelector('.badge')!.classList.contains('warn')).toBe(true)
    expect(text(el.querySelector('time'))).toMatch(/^2026-02-13 \d\d:00:00$/)
    expect(el.querySelector('time')!.getAttribute('datetime')).toBe('2026-02-13T10:00:00+01:00')
    expect(text(el.querySelector('.log-entry-head'))).toContain('Swagger Petstore')
  })

  it('has no service for the log of Mokapi', () => {
    const el = view(entry({ level: 'info', message: 'Mokapi is ready' }))

    expect(el.querySelector('.log-entry-head')!.children.length).toBe(2)
    expect(el.querySelector('.badge')!.classList.contains('info')).toBe(true)
  })

  it.each([['error', 'error'], ['warning', 'warn'], ['info', 'info'], ['debug', 'other'], ['trace', 'other']])('colors the level %s as %s', (level, tone) => {
    const el = view(entry({ level, message: 'text' }))

    expect(el.querySelector('.badge')!.classList.contains(tone)).toBe(true)
  })

  it('writes the text as it is and never as HTML', () => {
    const el = view(entry({ level: 'info', message: '<b>bold</b> & <script>alert(1)</script>' }))

    expect(el.querySelector('.log-entry-message')!.textContent).toBe('<b>bold</b> & <script>alert(1)</script>')
    expect(el.querySelector('.log-entry-message b')).toBeNull()
  })

  it('has the name Log entry', () => {
    const el = view(entry({ level: 'info', message: 'x' }))

    expect(el.getAttribute('aria-label')).toBe('Log entry')
  })
})
