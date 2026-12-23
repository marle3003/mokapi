import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed } from 'vue'

vi.mock('@/composables/dashboard', () => ({ getRouteName: (name: string) => computed(() => name) }))

import JobTags from './JobTags.vue'

function mountTags(tags: JobExecution['tags']) {
  return mount(JobTags, {
    props: { tags },
    global: { stubs: { RouterLink: { template: '<a class="router-link"><slot /></a>' } } },
  })
}

const valueOf = (wrapper: ReturnType<typeof mountTags>, key: string) =>
  wrapper.findAll('tbody tr').find(tr => tr.get('td').text() === key)!.findAll('td')[1]

describe('JobTags', () => {
  it('shows the file of a playground script with its URL and a badge', () => {
    const wrapper = mountTags({ name: 'sync', file: 'playground:///orders.ts', fileKey: 'abc' })

    expect(valueOf(wrapper, 'file').text()).toBe('playground:/orders.ts playground')
    expect(valueOf(wrapper, 'name').text()).toBe('sync')
    expect(wrapper.findAll('.badge')).toHaveLength(1)
  })

  it('shows the file of another script as it is, without a badge', () => {
    const wrapper = mountTags({ name: 'cron', file: 'cron.js', fileKey: 'abc' })

    expect(valueOf(wrapper, 'file').text()).toBe('cron.js')
    expect(wrapper.find('.badge').exists()).toBe(false)
  })
})
