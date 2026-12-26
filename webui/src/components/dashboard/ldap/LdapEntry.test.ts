import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadSearchDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

// The entry of a directory as the search shows it, over the mock of /api/services/ldap/{service}/entry (e2e/mocks/ldap.ts).

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/search-dashboard-api')
let LdapEntry: typeof import('./LdapEntry.vue').default
let wrapper: VueWrapper | undefined

async function mountEntry(dn: string, service = 'LDAP Testserver') {
  const mounted = await api.mountAt(LdapEntry, { service, dn })
  wrapper = mounted.wrapper
  const el = wrapper.element.parentElement as HTMLElement
  const attributes = () => Object.fromEntries([...el.querySelectorAll('tbody tr')].map(r => [text(r.children[0]), [...r.querySelectorAll('li')].map(li => text(li))]))
  return { el, attributes, router: mounted.router }
}

describe('LdapEntry', () => {
  beforeEach(async () => {
    api = await loadSearchDashboard()
    LdapEntry = (await import('./LdapEntry.vue')).default
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    document.body.innerHTML = ''
    resetDashboard()
  })

  it('shows the DN as its name with the badge LDAP, and the service with a link to it', async () => {
    const { el, router } = await mountEntry('cn=alice,cn=users,dc=mokapi,dc=io')

    expect(text(el.querySelector('.detail-name'))).toBe('cn=alice,cn=users,dc=mokapi,dc=io')
    expect(text(el.querySelector('.detail-header .badge'))).toBe('LDAP')
    const link = el.querySelector<HTMLAnchorElement>('.detail-header a')!
    expect(text(link)).toBe('LDAP Testserver')
    expect(router.resolve(link.getAttribute('href')!).path).toBe('/ldap/service/LDAP%20Testserver')
  })

  it('lists the attributes in the order of their names, with all their values', async () => {
    const { el, attributes } = await mountEntry('cn=bob,cn=users,dc=mokapi,dc=io')

    expect(Object.keys(attributes())).toEqual(['cn', 'mail', 'objectClass', 'sn', 'UserPassword;x-hash'])
    expect(attributes().mail).toEqual(['bob@mokapi.io', 'bob.builder@mokapi.io'])
    expect(attributes().objectClass).toEqual(['top', 'person', 'inetOrgPerson'])
    expect(el.querySelector('table')!.getAttribute('aria-label')).toBe('Attributes')
  })

  it('shows the password masked, whatever its name looks like, and never its value', async () => {
    const alice = await mountEntry('cn=alice,cn=users,dc=mokapi,dc=io')
    expect(alice.attributes().userPassword).toEqual(['********'])
    expect(text(alice.el)).not.toContain('s3cret')
    wrapper!.unmount()

    const bob = await mountEntry('cn=bob,cn=users,dc=mokapi,dc=io')
    expect(bob.attributes()['UserPassword;x-hash']).toEqual(['********', '********'])
    expect(text(bob.el)).not.toContain('4a7d1ed4')
  })

  it('names the root entry, which has an empty DN', async () => {
    const { el, attributes } = await mountEntry('')

    expect(text(el.querySelector('.detail-name'))).toBe('Root entry')
    expect(attributes().namingContexts).toEqual(['dc=mokapi,dc=io'])
  })

  it('asks for an entry of a service with a space in its name', async () => {
    await mountEntry('cn=carol,dc=second,dc=io', 'LDAP Second Server')

    expect(vi.mocked(globalThis.fetch).mock.calls.map(([url]) => String(url)))
      .toContain('/api/services/ldap/LDAP%20Second%20Server/entry?dn=cn%3Dcarol%2Cdc%3Dsecond%2Cdc%3Dio')
  })

  it('says LDAP entry not found for a DN that the directory does not have, without a view of attributes', async () => {
    const { el } = await mountEntry('cn=nobody,dc=mokapi,dc=io')

    expect(text(el.querySelector('.state-message h3'))).toBe('LDAP entry not found')
    expect(el.querySelector('table')).toBeNull()
  })

  it('says it could not be loaded and loads again with Try again', async () => {
    let failing = true
    answerBefore(url => failing && url.pathname.endsWith('/entry') ? new Response('boom', { status: 500 }) : undefined)
    const { el } = await mountEntry('cn=alice,cn=users,dc=mokapi,dc=io')
    expect(text(el.querySelector('.state-message h3'))).toBe('LDAP entry could not be loaded')

    failing = false
    ;[...el.querySelectorAll('button')].find(b => text(b) === 'Try again')!.click()
    await flushPromises()

    expect(text(el.querySelector('.detail-name'))).toBe('cn=alice,cn=users,dc=mokapi,dc=io')
  })

  it('shows loading while the entry is on its way', async () => {
    vi.mocked(globalThis.fetch).mockImplementation(() => new Promise(() => undefined))

    const { el } = await mountEntry('cn=alice,cn=users,dc=mokapi,dc=io')

    expect(text(el.querySelector('.spinner-border'))).toBe('Loading...')
  })
})
