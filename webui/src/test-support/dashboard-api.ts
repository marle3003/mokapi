import { defineComponent, type Component } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type RouteLocationRaw, type RouteRecordRaw, type RouterHistory } from 'vue-router'
import { vi } from 'vitest'
import { match, pageOfEvents } from '../../lib/events'

// The protocol independent part of the mock dashboard API for component tests. A protocol adapter
// (mail-dashboard-api.ts, ldap-dashboard-api.ts) adds its data and routes. Load the adapter with
// `await import()` after `vi.resetModules()` (see dashboard-lifecycle.ts): it must share vue-router
// and the module-level cache of composables/fetch.ts with the component under test.

// `Event` of lib/events.ts is not exported
export type MockEvent = Parameters<typeof match>[0] & { id: string }

export function json(body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { headers: { 'content-type': 'application/json' } }))
}

export function notFound() {
  return Promise.resolve(new Response('not found', { status: 404 }))
}

// The next load of everything that is shown, as the refresh interval of the page (`?refresh=`) does it.
export async function refreshAll() {
  const { useRefreshManager } = await import('@/composables/refresh-manager')
  useRefreshManager().refreshAll()
  await flushPromises()
}

// How often the stubbed `fetch` was asked for the API `path` (without its query).
export const requestCount = (path: string) =>
  vi.mocked(fetch).mock.calls.filter(([input]) => new URL(String(input), 'http://localhost').pathname === path).length

// Same answers as the operations `events` and `event` of e2e/mocks/dashboard.ts; keep them in line
// with those. `extra` answers what a protocol adds (return undefined for an unknown URL).
export function stubFetch(events: MockEvent[], extra: (url: URL) => Promise<Response> | undefined = () => undefined) {
  vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL) => {
    const url = new URL(String(input), 'http://localhost')
    const path = url.pathname

    if (path === '/api/events') {
      const labels = [...url.searchParams]
        .filter(([key]) => key.startsWith('traits['))
        .map(([key, value]) => ({ name: key.slice('traits['.length, -1), value }))
      const page = Number(url.searchParams.get('page') ?? 1)
      const size = Number(url.searchParams.get('size') ?? 25)
      const webhook = url.searchParams.get('http[webhook]')
      const stream = url.searchParams.get('http[stream]')
      const http = webhook || stream
        ? { ...(webhook ? { webhook: webhook === 'true' } : {}), ...(stream ? { stream: stream === 'true' } : {}) }
        : undefined
      const order = url.searchParams.get('order') === 'oldest' ? 'oldest' : 'newest'
      const failedParameter = url.searchParams.get('failed')
      const failed = failedParameter ? failedParameter === 'true' : undefined
      const { items, total } = pageOfEvents(events.filter(e => match(e, { labels, http, failed })), { page, size, order })
      return json({ items, page, size, total })
    }

    const eventId = path.match(/^\/api\/events\/(.+)$/)?.[1]
    if (eventId) {
      const event = events.find(e => e.id === eventId)
      return event ? json(event) : notFound()
    }

    return extra(url) ?? notFound()
  }))
}

// Lets `answer` reply first to what the stubbed fetch is asked, for a case the mock API doesn't have
// (e.g. a 500). It returns undefined for the requests that the stub answers as before.
export function answerBefore(answer: (url: URL) => Response | undefined) {
  const stubbed = globalThis.fetch
  vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const response = answer(new URL(String(input), 'http://localhost'))
    return response ? Promise.resolve(response) : stubbed(input, init)
  }))
}

const emptyPage = defineComponent({ render: () => null })

// Route records without a view: enough for `router-link` and `useRoute` to work.
export function viewlessRoutes(routes: { path: string, name: string }[]): RouteRecordRaw[] {
  return routes.map(route => ({ ...route, component: emptyPage }))
}

// Mounts a component with a memory router that is already at `location`. The router needs a
// current route that matches before the mount, otherwise vue-router warns about the empty path. A component that teleports its
// content (the panel of a log) needs to be `attached` to the document, whose element then stays until the test unmounts it.
// The memory history keeps no `back` in its state, which a log reads to see where the user came from: a test of that passes
// `createWebHistory()` (jsdom has a real one).
export async function mountWithRoutes(routes: RouteRecordRaw[], component: Component, props: Record<string, unknown>, location: RouteLocationRaw, attached = false, history: RouterHistory = createMemoryHistory()) {
  const router = createRouter({ history, routes })
  await router.push(location)
  const wrapper = mount(component, { props, global: { plugins: [router] }, ...(attached ? { attachTo: document.body } : {}) })
  await flushPromises()
  return { wrapper, router }
}
