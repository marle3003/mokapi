import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { ServiceLoadState } from '@/composables/service'
import LogDetailPanel from './LogDetailPanel.vue'

const RouterLinkStub = { props: ['to'], template: '<a><slot /></a>' }

const failed: ServiceLoadState = { status: 'failed', reason: 'Internal Server Error: boom' }
const notFound: ServiceLoadState = { status: 'notFound' }

function mountPanel(props: { fullView?: { name: string }, state?: ServiceLoadState, hasData?: boolean, neighbours?: { newer: boolean, older: boolean }, back?: string, backNarrowOnly?: boolean, embedded?: boolean, hideFullDetails?: boolean } = {}) {
  return mount(LogDetailPanel, {
    props: { label: 'Request details', fullView: { name: 'any' }, state: { status: 'ready' }, subject: 'HTTP request', ...props },
    slots: { default: '<p>panel content</p>' },
    global: { stubs: { RouterLink: RouterLinkStub } }
  })
}

describe('LogDetailPanel', () => {
  it('shows the slot and Full details for an existing event', () => {
    const panel = mountPanel()

    expect(panel.text()).toContain('panel content')
    expect(panel.text()).toContain('Full details')
    expect(panel.find('.log-detail-not-found').exists()).toBe(false)
  })

  describe('button back', () => {
    it('leads back to where the panel came from, closing the panel', async () => {
      const panel = mountPanel({ back: '/pet' })

      const back = panel.get('.log-detail-back')
      expect(back.text()).toBe('/pet')
      await back.trigger('click')

      expect(panel.emitted('close')).toHaveLength(1)
    })

    it('is left out without a place to lead back to', () => {
      expect(mountPanel().find('.log-detail-back').exists()).toBe(false)
    })

    it('can be marked as needed only where the log is out of sight, so that the stylesheet shows it there', () => {
      expect(mountPanel({ back: 'Requests', backNarrowOnly: true }).get('.log-detail-back').classes()).toContain('narrow-only')
      expect(mountPanel({ back: 'Requests' }).get('.log-detail-back').classes()).not.toContain('narrow-only')
    })
  })

  describe('embedded', () => {
    it('has Full details and nothing else: no Close, button back, Newer and Older', () => {
      const panel = mountPanel({ embedded: true, back: '/pet', neighbours: { newer: true, older: true } })

      expect(panel.findAll('.log-detail-actions > *').map(e => e.text())).toEqual(['Full details'])
      expect(panel.get('.log-detail-panel').classes()).toContain('is-embedded')
      expect(panel.text()).toContain('panel content')
    })

    it('is not docked without it', () => {
      expect(mountPanel().get('.log-detail-panel').classes()).not.toContain('is-embedded')
    })

    it('comes as a fallthrough attribute of the component that has the shell as its root', () => {
      const Protocol = { components: { LogDetailPanel }, template: '<log-detail-panel label="Request details" :state="{ status: \'ready\' }" subject="HTTP request"><p>x</p></log-detail-panel>' }
      const panel = mount(Protocol, { attrs: { embedded: '' }, global: { stubs: { RouterLink: RouterLinkStub } } })

      expect(panel.get('.log-detail-panel').classes()).toContain('is-embedded')
    })

    it('has no row of actions where Full details is left out', () => {
      const panel = mountPanel({ embedded: true, fullView: undefined })

      expect(panel.find('.log-detail-actions').exists()).toBe(false)
    })

    it.each([['not found', notFound], ['failed without data', failed]])('has no row of actions when the event is %s', (_, state) => {
      expect(mountPanel({ embedded: true, state }).find('.log-detail-actions').exists()).toBe(false)
    })

    it('still shows loading, a failure and not found', () => {
      expect(mountPanel({ embedded: true, state: notFound }).get('h2').text()).toBe('HTTP request not found')
      expect(mountPanel({ embedded: true, state: failed, hasData: true }).get('[role="alert"]').text()).toContain('could not be loaded')
    })
  })

  describe('hideFullDetails', () => {
    it('leaves out Full details but keeps the rest of the panel', () => {
      const panel = mountPanel({ hideFullDetails: true, neighbours: { newer: true, older: true } })

      expect(panel.findAll('.log-detail-actions > *').map(e => e.text() || e.attributes('aria-label'))).toEqual(['Newer', 'Older', 'Close'])
      expect(panel.text()).toContain('panel content')
    })

    it('leaves out the whole row of an embedded panel, Full details was all it had', () => {
      const panel = mountPanel({ embedded: true, hideFullDetails: true })

      expect(panel.find('.log-detail-actions').exists()).toBe(false)
      expect(panel.text()).toContain('panel content')
    })
  })

  describe('neighbours', () => {
    const button = (panel: ReturnType<typeof mountPanel>, text: string) => panel.findAll('button').find(b => b.text() === text)!

    it('has no Newer and Older without them', () => {
      const panel = mountPanel()

      expect(panel.findAll('button')).toHaveLength(1)
    })

    it('has Newer, Older, Full details and close in that order', () => {
      const panel = mountPanel({ neighbours: { newer: true, older: true } })

      const actions = panel.findAll('.log-detail-actions > *').map(e => e.text() || e.attributes('aria-label'))
      expect(actions).toEqual(['Newer', 'Older', 'Full details', 'Close'])
      expect(button(panel, 'Newer').attributes('title')).toBe('Newer (arrow up)')
      expect(button(panel, 'Older').attributes('title')).toBe('Older (arrow down)')
    })

    it.each([['Newer', 'newer'], ['Older', 'older']])('asks for the neighbour with %s', async (text, direction) => {
      const panel = mountPanel({ neighbours: { newer: true, older: true } })

      await button(panel, text).trigger('click')

      expect(button(panel, text).attributes('aria-disabled')).toBeUndefined()
      expect(panel.emitted('neighbour')).toEqual([[direction]])
    })

    it.each([['Newer', { newer: false, older: true }], ['Older', { newer: true, older: false }]])('keeps %s focusable but without action at the end', async (text, neighbours) => {
      const panel = mountPanel({ neighbours })

      await button(panel, text).trigger('click')

      expect(button(panel, text).attributes('aria-disabled')).toBe('true')
      expect(button(panel, text).attributes('disabled')).toBeUndefined()
      expect(button(panel, text).classes()).toContain('disabled')
      expect(panel.emitted('neighbour')).toBeUndefined()
    })

    it('has no Newer and Older for a request that is gone', () => {
      const panel = mountPanel({ state: notFound, neighbours: { newer: true, older: true } })

      expect(panel.text()).not.toContain('Newer')
      expect(panel.text()).not.toContain('Older')
    })
  })

  describe('not found', () => {
    it('names the missing subject and explains why with a link to the event store docs', () => {
      const panel = mountPanel({ state: notFound })

      expect(panel.get('h2').text()).toBe('HTTP request not found')
      expect(panel.text()).toContain('Mokapi keeps only the latest events and loses them when it restarts.')
      const link = panel.get('a[href]')
      expect(link.text()).toBe('Event store size')
      expect(link.attributes('href')).toBe('/docs/configuration/static/cli-flags#event-store-default-size')
    })

    it('replaces the slot and hides Full details', () => {
      const panel = mountPanel({ state: notFound })

      expect(panel.text()).not.toContain('panel content')
      expect(panel.text()).not.toContain('Full details')
    })

    it('still closes the panel', async () => {
      const panel = mountPanel({ state: notFound })

      await panel.get('button[aria-label="Close"]').trigger('click')

      expect(panel.emitted('close')).toHaveLength(1)
    })
  })

  describe('loading', () => {
    it('shows a spinner beside the content it has and keeps Full details', () => {
      const panel = mountPanel({ state: { status: 'loading' } })

      expect(panel.find('.spinner-border').exists()).toBe(true)
      expect(panel.text()).toContain('Full details')
      expect(panel.find('[role="alert"]').exists()).toBe(false)
      expect(panel.find('.log-detail-not-found').exists()).toBe(false)
    })

    it('shows no spinner once the event is there', () => {
      expect(mountPanel().find('.spinner-border').exists()).toBe(false)
    })
  })

  describe('failure', () => {
    const button = (panel: ReturnType<typeof mountPanel>, text: string) => panel.findAll('button').find(b => b.text() === text)

    it('says that the subject could not be loaded, with the reason, as an alert', () => {
      const panel = mountPanel({ state: failed })

      const alert = panel.get('[role="alert"]')
      expect(alert.get('h3').text()).toBe('HTTP request could not be loaded')
      expect(alert.text()).toContain('Internal Server Error: boom')
      expect(panel.find('.log-detail-not-found').exists()).toBe(false)
      expect(panel.text()).not.toContain('not found')
    })

    it('hides Full details without data, it would fail too', () => {
      expect(mountPanel({ state: failed }).text()).not.toContain('Full details')
    })

    it('asks the owner to load again with Try again', async () => {
      const panel = mountPanel({ state: failed })

      await button(panel, 'Try again')!.trigger('click')

      expect(panel.emitted('retry')).toHaveLength(1)
    })

    it('keeps Close and the button back', async () => {
      const panel = mountPanel({ state: failed, back: '/pet' })

      expect(panel.get('.log-detail-back').text()).toBe('/pet')
      await panel.get('.btn-close').trigger('click')
      expect(panel.emitted('close')).toHaveLength(1)
    })

    it('keeps Newer and Older, because another event may load', async () => {
      const panel = mountPanel({ state: failed, neighbours: { newer: true, older: true } })

      await button(panel, 'Older')!.trigger('click')

      expect(panel.emitted('neighbour')).toEqual([['older']])
    })

    describe('with data', () => {
      it('shows the content it has beside the failure and says that it is old', () => {
        const panel = mountPanel({ state: failed, hasData: true })

        expect(panel.text()).toContain('panel content')
        expect(panel.get('[role="alert"]').text()).toContain('What is shown below is the data of the last successful load.')
      })

      it('keeps a little space between the action row and the notice', () => {
        expect(mountPanel({ state: failed, hasData: true }).get('[role="alert"]').classes()).toContain('log-detail-notice')
      })

      it('keeps Full details', () => {
        expect(mountPanel({ state: failed, hasData: true }).text()).toContain('Full details')
      })
    })
  })
})
