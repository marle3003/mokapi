import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { MB } from '@/test-support/system-dashboard-api'
import { text } from '@/test-support/dom-queries'
import SearchIndexStatus from './SearchIndexStatus.vue'

const mountIndex = (index: SearchIndexStatus) => mount(SearchIndexStatus, { props: { index } })
const line = (wrapper: ReturnType<typeof mountIndex>) => text(wrapper.get('.system-index-line').element)

describe('SearchIndexStatus', () => {
  it('has the state, the directory, the documents and the size on disk in one line', () => {
    const index = mountIndex({ state: 'ready', location: '/tmp/mokapi/index', inMemory: false, documents: 1284, bytes: 18 * MB })

    expect(line(index)).toBe('Ready /tmp/mokapi/index · 1,284 documents · 18 MB on disk Move or turn off')
  })

  it('says that an index in memory is part of the Go heap, with no size on disk', () => {
    const index = mountIndex({ state: 'ready', inMemory: true, documents: 1284, bytes: 2 * MB })

    expect(line(index)).toBe('Ready In memory, part of the Go heap · 1,284 documents Move or turn off')
  })

  it('leaves out the numbers that are not there, an index of no documents has none to tell', () => {
    expect(line(mountIndex({ state: 'ready', location: '/data', inMemory: false }))).toBe('Ready /data Move or turn off')
    expect(line(mountIndex({ state: 'ready', location: '/data', inMemory: false, documents: 0, bytes: 0 }))).toBe('Ready /data · 0 documents · 0 B on disk Move or turn off')
  })

  it('says that the numbers follow while it is building', () => {
    const index = mountIndex({ state: 'building', location: '/tmp/mokapi/index', inMemory: false })

    expect(line(index)).toBe('Building /tmp/mokapi/index · the number of documents and the size follow when it is ready Move or turn off')
  })

  it('says it too for an index in memory that is building', () => {
    const index = mountIndex({ state: 'building', inMemory: true })

    expect(line(index)).toContain('In memory, part of the Go heap · the number of documents')
  })

  it('says that it is off and what that means, and offers to turn it on', () => {
    const index = mountIndex({ state: 'off', inMemory: false })

    expect(line(index)).toBe('Off The dashboard has no search and the index uses no memory Turn it on')
  })

  it('names the reason of a failure, in the color of an error that does not carry it alone', () => {
    const index = mountIndex({ state: 'failed', reason: 'open /var/index: permission denied', inMemory: false })

    expect(line(index)).toBe('Failed open /var/index: permission denied Move or turn off')
    expect(index.get('b').classes()).toContain('system-failed')
  })

  it('has a reason for a failure that gave none', () => {
    expect(line(mountIndex({ state: 'failed', inMemory: false }))).toContain('Failed The index could not be opened')
  })

  describe('the hint', () => {
    it('is closed at first, and opens below the line', async () => {
      const index = mountIndex({ state: 'ready', location: '/data', inMemory: false })
      const toggle = index.get('button')
      expect(toggle.attributes('aria-expanded')).toBe('false')
      expect(index.find('.system-hint').exists()).toBe(false)

      await toggle.trigger('click')

      expect(toggle.attributes('aria-expanded')).toBe('true')
      const hint = index.get('.system-hint')
      expect(hint.findAll('pre').map(pre => pre.text())).toEqual(['--api-search-index-path /data/index', '--api-search-enabled false'])
      expect(text(hint.element)).toContain('In Kubernetes an emptyDir with medium: Memory counts towards the container limit.')
    })

    it('closes again with the same button', async () => {
      const index = mountIndex({ state: 'ready', location: '/data', inMemory: false })

      await index.get('button').trigger('click')
      await index.get('button').trigger('click')

      expect(index.find('.system-hint').exists()).toBe(false)
    })

    it('says how to turn it on if it is off, and nothing about moving it', async () => {
      const index = mountIndex({ state: 'off', inMemory: false })

      await index.get('button').trigger('click')

      expect(index.get('.system-hint').findAll('pre').map(pre => pre.text())).toEqual(['--api-search-enabled true'])
      expect(text(index.get('.system-hint').element)).not.toContain('emptyDir')
    })
  })
})
