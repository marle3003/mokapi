import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { api, MB, memory, store } from '@/test-support/system-dashboard-api'
import { text } from '@/test-support/dom-queries'
import MemoryBar from './MemoryBar.vue'

// 80 MB of events in a heap of 200 MB, 300 MB used of a container of 512 MB
const events = () => [api('http', 'Orders', [store(MB, 80)])]
const inContainer = (container: ContainerMemory) => memory(events(), 200 * MB, container)

const mountBar = (answer: SystemMemory) => mount(MemoryBar, { props: { memory: answer } })
const parts = (bar: ReturnType<typeof mountBar>) => bar.findAll('.system-bar-part').map(part => part.classes().find(c => c.startsWith('is-')))
const legend = (bar: ReturnType<typeof mountBar>) => bar.findAll('.system-legend li').map(li => text(li.element))

describe('MemoryBar', () => {
  it('splits the container: event stores, the rest of the Go heap, outside of it and free up to the limit', () => {
    const bar = mountBar(inContainer({ usage: 300 * MB, limit: 512 * MB }))

    expect(parts(bar)).toEqual(['is-events', 'is-rest', 'is-outside', 'is-free'])
    expect(bar.findAll<HTMLElement>('.system-bar-part').map(part => parseFloat(part.element.style.width))).toEqual([15.625, 23.4375, 19.5313, 41.4063])
  })

  it('has every number as text in the legend, the estimate with its sign, and says what the rest is', () => {
    const bar = mountBar(inContainer({ usage: 300 * MB, limit: 512 * MB }))

    expect(legend(bar)).toEqual([
      'Event stores ≈ 80 MB',
      'Rest of the Go heap 120 MB specs, scripts, Kafka records, mails, search index',
      'Outside the Go heap 100 MB',
      'Free 212 MB',
    ])
  })

  it('names the whole bar for a screen reader, so that nothing depends on its colors', () => {
    const bar = mountBar(inContainer({ usage: 300 * MB, limit: 512 * MB }))

    const picture = bar.get('[role="img"]')
    expect(picture.attributes('aria-label')).toBe('Event stores ≈ 80 MB, Rest of the Go heap 120 MB, Outside the Go heap 100 MB, Free 212 MB')
    expect(bar.findAll('.system-bar-swatch').every(swatch => swatch.attributes('aria-hidden') === 'true')).toBe(true)
  })

  it('ends at the usage without a limit, so there is no free part', () => {
    const bar = mountBar(inContainer({ usage: 300 * MB }))

    expect(parts(bar)).toEqual(['is-events', 'is-rest', 'is-outside'])
    expect(legend(bar).join(' ')).not.toContain('Free')
  })

  it('splits only the Go heap without a container', () => {
    const bar = mountBar(memory(events(), 200 * MB))

    expect(parts(bar)).toEqual(['is-events', 'is-rest'])
    expect(bar.get('[role="img"]').attributes('aria-label')).toBe('Event stores ≈ 80 MB, Rest of the Go heap 120 MB')
  })

  it('shows an estimate above the heap as the heap, the rest is 0', () => {
    const bar = mountBar(memory([api('http', 'Orders', [store(MB, 300)])], 200 * MB))

    expect(legend(bar)[1]).toMatch(/^Rest of the Go heap 0 B/)
  })

  it('has parts for a bar of nothing but no width', () => {
    const bar = mountBar(memory([], 0))

    expect(bar.findAll<HTMLElement>('.system-bar-part').map(part => part.element.style.width)).toEqual(['0%', '0%'])
  })
})
