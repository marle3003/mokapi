import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'

const entry = ref<LdapEntry | null>(null)
const isLoading = ref(true)
const error = ref<string | null>(null)
const notFound = ref(false)
const refresh = vi.fn()
const close = vi.fn()
const getLdapEntry = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getLdapEntry }) }),
}))

import { useLdapEntry } from './use-ldap-entry'

const alice: LdapEntry = { dn: 'cn=alice,dc=mokapi,dc=io', attributes: { cn: ['alice'], userPassword: ['********'] } }

function mountUseLdapEntry(service: () => string, dn: () => string) {
  let result!: ReturnType<typeof useLdapEntry>
  const wrapper = mount(defineComponent({
    setup() {
      result = useLdapEntry(service, dn)
      return () => null
    },
  }))
  return { result, wrapper }
}

describe('useLdapEntry', () => {
  beforeEach(() => {
    entry.value = null
    isLoading.value = true
    error.value = null
    notFound.value = false
    vi.clearAllMocks()
    getLdapEntry.mockImplementation(() => ({ entry, isLoading, error, notFound, refresh, close }))
  })

  it('asks the dashboard for the entry of the service, an empty DN is the root entry', () => {
    mountUseLdapEntry(() => 'HR Directory', () => '')

    expect(getLdapEntry).toHaveBeenCalledWith('HR Directory', '')
  })

  it('is loading, then has the entry', async () => {
    const { result } = mountUseLdapEntry(() => 'HR', () => alice.dn)
    expect(result.state.value).toEqual({ status: 'loading' })
    expect(result.entry.value).toBeUndefined()

    entry.value = alice
    isLoading.value = false
    await nextTick()

    expect(result.entry.value).toEqual(alice)
    expect(result.state.value).toEqual({ status: 'ready' })
  })

  it('is not found for an entry that the directory does not have, and failed with the reason for anything else', async () => {
    const { result } = mountUseLdapEntry(() => 'HR', () => alice.dn)

    notFound.value = true
    await nextTick()
    expect(result.state.value).toEqual({ status: 'notFound' })

    notFound.value = false
    error.value = 'Error: Internal Server Error: boom'
    await nextTick()
    expect(result.state.value).toEqual({ status: 'failed', reason: 'Error: Internal Server Error: boom' })
  })

  it('keeps the entry while a reload fails, the view puts the failure beside it', async () => {
    const { result } = mountUseLdapEntry(() => 'HR', () => alice.dn)
    entry.value = alice
    await nextTick()

    error.value = 'Error: Bad Gateway'
    await nextTick()

    expect(result.entry.value).toEqual(alice)
    expect(result.state.value).toEqual({ status: 'failed', reason: 'Error: Bad Gateway' })
  })

  it('tries again', () => {
    const { result } = mountUseLdapEntry(() => 'HR', () => alice.dn)

    result.retry()

    expect(refresh).toHaveBeenCalledOnce()
  })

  it('asks for the entry of another DN and closes the first request', async () => {
    const dn = ref(alice.dn)
    mountUseLdapEntry(() => 'HR', () => dn.value)

    dn.value = 'cn=bob,dc=mokapi,dc=io'
    await nextTick()

    expect(close).toHaveBeenCalledOnce()
    expect(getLdapEntry).toHaveBeenLastCalledWith('HR', 'cn=bob,dc=mokapi,dc=io')
  })

  it('closes the request when the view is removed', () => {
    const { wrapper } = mountUseLdapEntry(() => 'HR', () => alice.dn)

    wrapper.unmount()

    expect(close).toHaveBeenCalledOnce()
  })
})
