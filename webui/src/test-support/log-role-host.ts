import { defineComponent, h, type Component } from 'vue'
import { provideLogRole, type LogRole } from '@/composables/log-role'

// Hosts a log in the role that the frame of a service gives it (see `LogRole`), none for a log outside of the frame.
// Import this file after `vi.resetModules()`, like the protocol adapters: the log and the host must share the module
// that holds the injection key.
export function withLogRole(log: Component, role: LogRole | undefined) {
  return defineComponent({
    setup(_, { attrs }) {
      provideLogRole(role)
      return () => h(log, attrs)
    },
  })
}
