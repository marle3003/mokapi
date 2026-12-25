import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import ServiceHeader from './ServiceHeader.vue'

let wrapper: VueWrapper | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

function mountHeader(props: Record<string, unknown> = {}) {
  wrapper = mount(ServiceHeader, { props: { type: 'Kafka', name: 'Kafka World', ...props }, global: { stubs: { ExportMenu: true } } })
  return wrapper
}

describe('ServiceHeader', () => {
  it('shows the protocol, the name and Export in one row, in the region Service header', () => {
    const header = mountHeader()

    // not `Info`: the header of a topic is that region, and both are on the page when a topic is selected
    expect(header.attributes('aria-label')).toBe('Service header')
    expect(header.get('[data-testid="service-type"]').text()).toBe('Kafka')
    expect(header.get('[data-testid="service-name"]').text()).toBe('Kafka World')
    expect(header.findComponent({ name: 'ExportMenu' }).exists()).toBe(true)
  })

  it('leads from the name to the overview when the view has one beside it', async () => {
    const header = mountHeader({ overviewLink: true })

    const name = header.get('button[data-testid="service-name"]')
    expect(name.attributes('title')).toBe('Overview of the service')
    await name.trigger('click')

    expect(header.emitted('overview')).toHaveLength(1)
  })

  // the name of a service without an overview (LDAP) is text, a button that does nothing would only mislead
  it('shows the name as plain text without an overview', () => {
    const header = mountHeader()

    expect(header.find('button[data-testid="service-name"]').exists()).toBe(false)
    expect(header.get('[data-testid="service-name"]').element.tagName).toBe('P')
  })
})
