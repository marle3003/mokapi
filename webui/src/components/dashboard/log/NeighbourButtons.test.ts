import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NeighbourButtons from './NeighbourButtons.vue'

const mountButtons = (neighbours = { newer: true, older: true }) => mount(NeighbourButtons, { props: { neighbours } })
const button = (wrapper: ReturnType<typeof mountButtons>, text: string) => wrapper.findAll('button').find(b => b.text() === text)!

describe('NeighbourButtons', () => {
  it('has Newer and Older with the arrow key in the tooltip', () => {
    const wrapper = mountButtons()

    expect(wrapper.findAll('button').map(b => b.text())).toEqual(['Newer', 'Older'])
    expect(button(wrapper, 'Newer').attributes('title')).toBe('Newer (arrow up)')
    expect(button(wrapper, 'Older').attributes('title')).toBe('Older (arrow down)')
  })

  it.each([['Newer', 'newer'], ['Older', 'older']])('asks for the neighbour with %s', async (text, direction) => {
    const wrapper = mountButtons()

    await button(wrapper, text).trigger('click')

    expect(wrapper.emitted('neighbour')).toEqual([[direction]])
  })

  it.each([['Newer', { newer: false, older: true }], ['Older', { newer: true, older: false }]])('keeps %s focusable but without action at the end', async (text, neighbours) => {
    const wrapper = mountButtons(neighbours)

    await button(wrapper, text).trigger('click')

    expect(button(wrapper, text).attributes('aria-disabled')).toBe('true')
    expect(button(wrapper, text).attributes('disabled')).toBeUndefined()
    expect(wrapper.emitted('neighbour')).toBeUndefined()
  })
})
