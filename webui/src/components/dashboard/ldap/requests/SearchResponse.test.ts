import { afterEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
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
  // a failing test must not leave its teleported dialog behind for the next one
  enableAutoUnmount(afterEach)

  it('right-aligns the number of attributes, a number at the end of a table', () => {
    const wrapper = mountResponse()

    const header = wrapper.find('thead th:last-child')
    expect(header.text()).toBe('Attributes')
    expect(header.classes()).toContain('num')
    expect(wrapper.findAll('tbody td.num').map(td => td.text())).toEqual(['2', '0'])
  })

  // the dialog with the attributes is teleported to the body
  async function showValues(values: string[]) {
    const response = { status: 'Success', results: [{ dn: 'cn=alice', attributes: { description: values } }] } as unknown as LdapSearchResponse
    const wrapper = mount(SearchResponse, { props: { response }, attachTo: document.body })
    await wrapper.get('tbody tr').trigger('click')
    return document.body.querySelector('.modal-body tbody td:last-child')!
  }

  it('shows markup in an attribute value as text', async () => {
    const cell = await showValues(['<img src=x onerror=alert(1)>'])

    expect(cell.querySelector('img')).toBeNull()
    expect(cell.textContent?.trim()).toBe('<img src=x onerror=alert(1)>')
  })

  it('shows each value of an attribute on its own line', async () => {
    const cell = await showValues(['first', 'second', 'third'])

    const nodes = [...cell.childNodes]
      .filter(node => node.nodeType !== Node.COMMENT_NODE && (node.nodeName === 'BR' || node.textContent?.trim()))
      .map(node => node.nodeName === 'BR' ? '<br>' : node.textContent?.trim())
    expect(nodes).toEqual(['first', '<br>', 'second', '<br>', 'third'])
  })

  it('leaves the cell of an attribute without values empty', async () => {
    const cell = await showValues([])

    expect(cell.textContent).toBe('')
    expect(cell.querySelector('br')).toBeNull()
  })
})
