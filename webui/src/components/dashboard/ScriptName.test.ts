import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import ScriptName from './ScriptName.vue'

// the component has more than one root node: a parent shows how its text reads
const mountIn = (name: string) => mount({ render: () => h('p', [h(ScriptName, { name })]) })

describe('ScriptName', () => {
  it('shows the name of a script as it is, without a badge', () => {
    const wrapper = mountIn('examples/mokapi/pets.js')

    expect(wrapper.text()).toBe('examples/mokapi/pets.js')
    expect(wrapper.find('.badge').exists()).toBe(false)
  })

  it('shows a playground script with its URL and the badge playground', () => {
    const wrapper = mountIn('playground:///orders.ts')

    expect(wrapper.text()).toBe('playground:/orders.ts playground')
    expect(wrapper.get('.badge').text()).toBe('playground')
  })
})
