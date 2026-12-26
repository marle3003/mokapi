import { inject, provide, type InjectionKey } from 'vue'

// The frame of a service shows a log twice while a request, message or mail is open: the log of an entry
// (the requests of a path, the calls of all webhooks) on the right, the log of the service on the left. The role
// tells a log what it may do, so that only one of them opens a panel and reacts to the keys.
// - `owner`: the log on the left. It owns the selection, the panel, the keys and Newer and Older
// - `opener`: the log on the right. A click adds a history step that shows the request on the other side,
//   it has no selection, no panel and no keys
// - `link`: a log in a view that has no other side for a request, e.g. the search. A click goes to the page of the row,
//   with no selection, no panel and no keys
// A log without a role (outside of the frame) does what it always did: selection and docked panel.
export type LogRole = 'owner' | 'opener' | 'link'

const logRoleKey: InjectionKey<LogRole | undefined> = Symbol('logRole')

// the logs below this component have the role, none takes it away from them (a tab whose log the frame doesn't own)
export function provideLogRole(role: LogRole | undefined) {
    provide(logRoleKey, role)
}

export function useLogRole(): LogRole | undefined {
    return inject(logRoleKey, undefined)
}
