import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { labelled, text } from '@/test-support/dom-queries'

// the Markdown of the description resolves relative links with the current route
vi.mock('@/router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ currentRoute: { value: { path: '/dashboard' } } }),
}))

import ServiceFacts from './ServiceFacts.vue'

const mountFacts = (service: Partial<Service>) => mount(ServiceFacts, { props: { service: service as Service } })

describe('ServiceFacts', () => {
  it('shows the description as Markdown, the version and the contact of the specification', () => {
    const wrapper = mountFacts({
      description: 'Everything about your **pets**',
      version: '1.0.7',
      contact: { name: 'Mokapi Team', url: 'https://mokapi.io', email: 'team@mokapi.io' },
    })

    expect(wrapper.get('[aria-label="Description"] strong').text()).toBe('pets')
    expect(text(labelled(wrapper.element, 'Version'))).toBe('1.0.7')
    const contact = wrapper.get('[data-testid="service-contact"]')
    expect(contact.get('a[href="https://mokapi.io"]').text()).toBe('Mokapi Team')
    expect(wrapper.get('[data-testid="service-mail"]').attributes('href')).toBe('mailto:team@mokapi.io')
  })

  it('names what the facts are, so a screen reader finds them', () => {
    const wrapper = mountFacts({ version: '1.0.7' })

    expect(wrapper.get('section').attributes('aria-label')).toBe('Facts')
    expect(wrapper.get('dt').text()).toBe('Version')
  })

  it('shows the name of a contact without a link as text', () => {
    const wrapper = mountFacts({ contact: { name: 'Mokapi Team' } as Service['contact'] })

    expect(wrapper.get('[data-testid="service-contact"] li').text()).toBe('Mokapi Team')
    expect(wrapper.find('[data-testid="service-contact"] a').exists()).toBe(false)
  })

  it('shows a link as an icon for a contact that has no name', () => {
    const wrapper = mountFacts({ contact: { url: 'https://mokapi.io' } as Service['contact'] })

    expect(wrapper.get('[data-testid="service-contact"] a').attributes('href')).toBe('https://mokapi.io')
    expect(wrapper.find('[data-testid="service-contact"] .bi-link').exists()).toBe(true)
  })

  it('leaves out what the specification does not say', () => {
    const wrapper = mountFacts({ description: '', version: '', contact: undefined })

    expect(wrapper.find('[aria-label="Description"]').exists()).toBe(false)
    expect(wrapper.find('dl').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
  })

  it('leaves out the contact without version, and the version without contact', () => {
    const onlyContact = mountFacts({ contact: { name: 'Mokapi Team' } as Service['contact'] })
    const onlyVersion = mountFacts({ version: '2.0' })

    expect(onlyContact.findAll('dt').map(d => d.text())).toEqual(['Contact'])
    expect(onlyVersion.findAll('dt').map(d => d.text())).toEqual(['Version'])
  })
})
