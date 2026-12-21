import { beforeEach, describe, expect, it, vi } from 'vitest'

const useFetch = vi.fn()
vi.mock('./fetch', () => ({ useFetch }))

describe('dashboard backend getEvents', () => {
  beforeEach(() => {
    useFetch.mockReset()
    useFetch.mockReturnValue({ data: null, isLoading: false, close: () => {} })
  })

  async function requestedUrl(query: { order?: 'newest' | 'oldest' }) {
    const { dashboard } = await import('./dashboard.backend')
    dashboard.getEvents({ labels: [{ name: 'namespace', value: 'http' }], page: 2, size: 10, ...query })
    return useFetch.mock.calls[0][0] as string
  }

  it('sends order when the query asks for one', async () => {
    expect(await requestedUrl({ order: 'oldest' })).toBe('/api/events?traits%5Bnamespace%5D=http&page=2&size=10&order=oldest')
  })

  it('leaves order out when the query has none, so other logs keep their URL', async () => {
    expect(await requestedUrl({})).toBe('/api/events?traits%5Bnamespace%5D=http&page=2&size=10')
  })
})
