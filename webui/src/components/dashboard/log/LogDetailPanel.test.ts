import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import LogDetailPanel from './LogDetailPanel.vue'

const RouterLinkStub = { props: ['to'], template: '<a><slot /></a>' }

function mountPanel(props: { notFound?: string } = {}) {
  return mount(LogDetailPanel, {
    props: { label: 'Request details', fullView: { name: 'any' }, ...props },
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

  describe('not found', () => {
    it('names the missing subject and explains why with a link to the event store docs', () => {
      const panel = mountPanel({ notFound: 'HTTP request' })

      expect(panel.get('h2').text()).toBe('HTTP request not found')
      expect(panel.text()).toContain('Mokapi keeps only the latest events and loses them when it restarts.')
      const link = panel.get('a[href]')
      expect(link.text()).toBe('Event store size')
      expect(link.attributes('href')).toBe('/docs/configuration/static/mokapi#event-store-default-size')
    })

    it('replaces the slot and hides Full details', () => {
      const panel = mountPanel({ notFound: 'HTTP request' })

      expect(panel.text()).not.toContain('panel content')
      expect(panel.text()).not.toContain('Full details')
    })

    it('still closes the panel', async () => {
      const panel = mountPanel({ notFound: 'HTTP request' })

      await panel.get('button[aria-label="Close"]').trigger('click')

      expect(panel.emitted('close')).toHaveLength(1)
    })
  })
})
