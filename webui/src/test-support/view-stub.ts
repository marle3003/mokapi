import { defineComponent, getCurrentInstance, h } from 'vue'

// Stands in for a view that the test doesn't look into (the panel of an event, the view of a path): it renders an empty element
// with the class `stub-<name>` and keeps what it was given in `$attrs`, which a test reads through
// `wrapper.findComponent({ name })`. The role that its logs would have is in `data-log-role`. Use it as
//   vi.mock('../http/HttpPath.vue', async () => (await import('@/test-support/view-stub')).viewStub('http-path'))
export function viewStub(name: string) {
  return {
    default: defineComponent({
      name,
      inheritAttrs: false,
      setup() {
        const role = providedLogRole()
        return () => h('div', { class: `stub stub-${name}`, 'data-log-role': role })
      },
    }),
  }
}

// The nearest provided log role. `useLogRole()` can't be used: vitest keeps the result of a mock factory when a test resets the
// modules, so this file and the component under test would have their own injection key.
function providedLogRole(): string | undefined {
  // `provides` is not in the public type of an instance
  let provides = (getCurrentInstance()?.parent as unknown as { provides?: object } | null)?.provides as object | null | undefined
  while (provides) {
    const key = Object.getOwnPropertySymbols(provides).find(symbol => symbol.description === 'logRole')
    if (key) {
      return (provides as Record<symbol, string | undefined>)[key]
    }
    provides = Object.getPrototypeOf(provides)
  }
  return undefined
}
