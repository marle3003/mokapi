import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { RunBars as Bars } from '@/composables/job'
import RunBars from './RunBars.vue'

const bars: Bars = {
  bars: [
    { id: 'a', status: 'Success', height: 'low', tooltip: '2025-05-01 09:00:00 Success' },
    { id: 'b', status: 'Warning', height: 'medium', tooltip: '2025-05-01 09:01:00 Warning: order 1038 has no customer' },
    { id: 'c', status: 'Error', height: 'full', tooltip: '2025-05-01 09:02:00 Error: connection refused' },
  ],
  label: '1 of the last 3 runs failed',
  note: 'Last 3 runs, newest on the right',
}

const mountBars = () => mount(RunBars, { props: { runBars: bars } })

describe('RunBars', () => {
  it('is one image for screen readers, named by how many runs failed', () => {
    const wrapper = mountBars()

    const image = wrapper.get('[role="img"]')
    expect(image.attributes('aria-label')).toBe('1 of the last 3 runs failed')
    expect(image.find('button, a, [tabindex]').exists()).toBe(false)
  })

  it('has one bar per run, the oldest first, with the height that repeats the status', () => {
    const wrapper = mountBars()

    expect(wrapper.findAll('.run-bar').map(bar => bar.classes().filter(name => name !== 'run-bar'))).toEqual([
      ['run-bar-low'], ['run-bar-medium'], ['run-bar-full'],
    ])
  })

  it('tells time, status and reason of a run in the tooltip of its bar', () => {
    const wrapper = mountBars()

    expect(wrapper.findAll('.run-bar').map(bar => bar.attributes('title'))).toEqual(bars.bars.map(bar => bar.tooltip))
  })

  it('opens the run of the bar that is clicked', async () => {
    const wrapper = mountBars()

    await wrapper.findAll('.run-bar')[1].trigger('click')

    expect(wrapper.emitted('open')).toEqual([['b']])
  })

  it('says which runs it shows, below the bars', () => {
    const wrapper = mountBars()

    expect(wrapper.get('.run-bars-note').text()).toBe('Last 3 runs, newest on the right')
  })
})
