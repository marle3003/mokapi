import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SearchResponse from './SearchResponse.vue'

function mountResponse() {
  const response = {
    status: 'Success',
    results: [
      { dn: 'cn=alice,dc=mokapi,dc=io', attributes: { cn: ['alice'], mail: ['alice@mokapi.io'] } },
      { dn: 'cn=empty,dc=mokapi,dc=io', attributes: {} },
    ],
  } as unknown as LdapSearchResponse
  return mount(SearchResponse, { props: { response }, attachTo: document.body })
}

describe('SearchResponse', () => {
  it('right-aligns the number of attributes, a number at the end of a table', () => {
    const wrapper = mountResponse()

    const header = wrapper.find('thead th:last-child')
    expect(header.text()).toBe('Attributes')
    expect(header.classes()).toContain('num')
    expect(wrapper.findAll('tbody td.num').map(td => td.text())).toEqual(['2', '0'])
    wrapper.unmount()
  })
})
