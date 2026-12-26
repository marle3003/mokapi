import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { provideLogRole, useLogRole, type LogRole } from './log-role'

function roleSeenBy(role?: LogRole, outer?: LogRole): LogRole | undefined {
  let seen: LogRole | undefined
  const log = defineComponent({
    setup() {
      seen = useLogRole()
      return () => null
    },
  })
  const scope = defineComponent({
    setup() {
      provideLogRole(role)
      return () => h('div', [h(log)])
    },
  })
  mount(defineComponent({
    setup() {
      if (outer) {
        provideLogRole(outer)
      }
      return () => h(scope)
    },
  }))
  return seen
}

describe('log role', () => {
  it.each(['owner', 'opener', 'link'] as const)('is given to the logs below the component that provides %s', (role) => {
    expect(roleSeenBy(role)).toBe(role)
  })

  it('is none outside of the frame', () => {
    expect(roleSeenBy()).toBeUndefined()
  })

  it('can be taken away below a component with a role: a log of a tab that the frame does not own keeps its panel', () => {
    expect(roleSeenBy(undefined, 'owner')).toBeUndefined()
  })
})
