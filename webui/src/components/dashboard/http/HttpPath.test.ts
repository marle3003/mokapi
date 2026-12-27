import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { defineComponent, h, type PropType } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { json, refreshAll } from '@/test-support/dashboard-api'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
// the request log has its own tests
vi.mock('./Requests.vue', () => ({
  default: {
    props: ['serviceName', 'path', 'method', 'heading'],
    template: '<section data-testid="requests-stub" :data-method="method">{{ heading }}</section>',
  },
}))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpPath: typeof import('./HttpPath.vue').default
// the view of the service decides which method is shown (`useSelectedMethod`), here a host does
let PathHost: ReturnType<typeof defineComponent>

const petById = '/pet/{petId}'

// The path as the service lists it: its operations with their numbers
function pathOf(path: string, requests: Record<string, [number, number, number]> = {}, app = 'Swagger Petstore'): HttpPath {
  const found = api.apps.find(a => a.name === app)!.paths.find(p => p.path === path)!
  return {
    ...found,
    operations: found.operations.map(o => {
      const [requests_total, requests_errors_total, request_timestamp] = requests[o.method] ?? [0, 0, 0]
      return { ...o, metrics: { requests_total, requests_errors_total, request_timestamp } }
    }),
  } as unknown as HttpPath
}

async function mountPath(path: HttpPath, method?: string, app = 'Swagger Petstore', methodTarget?: (method: string) => RouteLocationRaw) {
  const service = api.apps.find(a => a.name === app) as unknown as HttpService
  const url = `/http/services/${app}/paths${path.path}${method ? `/${method}` : ''}`
  const { wrapper, router } = await api.mountAt(PathHost, { service, path, method, methodTarget }, url)
  await flushPromises()
  return { view: wrapper, router }
}

type View = Awaited<ReturnType<typeof mountPath>>['view']
const buttons = (view: View) => view.findAll('[role="button"][aria-pressed]')
const labels = (view: View) => buttons(view).map(b => text(b.element))
const pressed = (view: View) => buttons(view).filter(b => b.attributes('aria-pressed') === 'true').map(b => text(b.element))
const operationId = (view: View) => view.find('[data-testid="operation-id"]').text()

// The operations of the path are answered by `answer`, everything else by the stub of the mock
function answerOperationsWith(answer: () => Promise<Response>) {
  const base = globalThis.fetch
  const stub = vi.fn((input: RequestInfo | URL, init?: RequestInit) => /\/operations\?/.test(String(input)) ? answer() : base(input, init))
  vi.stubGlobal('fetch', stub)
  return () => stub.mock.calls.filter(([input]) => /\/operations\?/.test(String(input))).length
}
const fails = () => Promise.resolve(new Response('boom', { status: 500, statusText: 'Internal Server Error' }))
const answersNothing = () => Promise.resolve(new Response('[]', { headers: { 'content-type': 'application/json' } }))

describe('HttpPath', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    HttpPath = (await import('./HttpPath.vue')).default
    const { useSelectedMethod } = await import('@/composables/http-path')
    PathHost = defineComponent({
      props: {
        service: { type: Object as PropType<HttpService>, required: true },
        path: { type: Object as PropType<HttpPath>, required: true },
        method: String,
        methodTarget: Function as PropType<(method: string) => RouteLocationRaw>,
      },
      setup(props) {
        const { methods, selected } = useSelectedMethod(() => props.path.operations, () => props.method, () => props.path.path)
        return () => h(HttpPath, { service: props.service, path: props.path, methods: methods.value, selected: selected.value, methodTarget: props.methodTarget })
      },
    })
  })

  afterEach(resetDashboard)

  it('shows the path as title and the buttons of its methods', async () => {
    const { view } = await mountPath(pathOf(petById))

    expect(view.get('h1').text()).toBe(petById)
    expect(view.get('[role="group"]').attributes('aria-label')).toBe('Method')
  })

  // Chrome breaks after a slash nowhere, so a long path would break inside a word of the title
  it('lets a long title break after a slash, so no word of the path is split', async () => {
    const long = '/organizations/{organizationId}/projects/{projectId}/rollbacks'
    const { view } = await mountPath({ ...pathOf(petById), path: long })

    const title = view.get('h1')
    expect(title.text()).toBe(long)
    expect(title.html()).toContain('organizations/<wbr>')
    expect(title.html()).toContain('{projectId}')
    expect(title.html()).not.toMatch(/\{project<wbr>/)
    expect(title.html()).not.toMatch(/rollbacks<wbr>/)
  })

  it('has the star that pins the path beside the title', async () => {
    const { view } = await mountPath(pathOf(petById))

    const star = view.get('.path-header .pin-button')
    expect(star.attributes('aria-label')).toBe(`Pin ${petById}`)
    expect(star.attributes('aria-pressed')).toBe('false')
  })

  it('lists the methods in the order of the table and marks the first one for the path', async () => {
    const { view } = await mountPath(pathOf(petById))

    expect(labels(view)).toEqual(['GET', 'POST', 'DELETE'])
    expect(pressed(view)).toEqual(['GET'])
  })

  it('shows the method of the URL', async () => {
    const { view } = await mountPath(pathOf(petById), 'post')

    expect(pressed(view)).toEqual(['POST'])
    expect(view.get('[data-testid="summary"]').text()).toBe('Updates a pet in the store with form data')
  })

  it('shows the description of the selected method only', async () => {
    const { view } = await mountPath(pathOf(petById))

    expect(view.get('[data-testid="summary"]').text()).toBe('Returns a single pet')
    expect(view.findAll('[data-testid="http-operation"]')).toHaveLength(1)
  })

  it('links every method to its URL, so a new tab or a copied link shows it', async () => {
    const { view, router } = await mountPath(pathOf(petById))

    const hrefs = buttons(view).map(b => b.attributes('href'))
    expect(hrefs).toEqual(['get', 'post', 'delete'].map(m => router.resolve({ name: 'httpEndpoint', params: { service: 'Swagger Petstore', endpoint: ['pet', '{petId}', m] } }).href))
  })

  it('links every method to the target it is given, e.g. a view that shows the path inside of another page', async () => {
    const { view, router } = await mountPath(pathOf(petById), undefined, 'Swagger Petstore', method => ({ name: 'httpServiceLog', params: { service: 'Swagger Petstore' }, query: { method } }))

    const hrefs = buttons(view).map(b => b.attributes('href'))
    expect(hrefs).toEqual(['get', 'post', 'delete'].map(m => router.resolve({ name: 'httpServiceLog', params: { service: 'Swagger Petstore' }, query: { method: m } }).href))
  })

  it('switches to another method with a new history entry', async () => {
    const { view, router } = await mountPath(pathOf(petById))
    const before = router.currentRoute.value.fullPath

    await buttons(view)[1]!.trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.params.endpoint).toEqual(['pet', '{petId}', 'post'])
    router.back()
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe(before)
  })

  it('does nothing when the shown method is clicked, so the history stays', async () => {
    const { view, router } = await mountPath(pathOf(petById))
    const before = router.currentRoute.value.fullPath

    await buttons(view)[0]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe(before)
    await buttons(view)[1]!.trigger('click')
    await flushPromises()
    router.back()
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe(before)
  })

  it('follows the method of the URL when it changes, also back to the path', async () => {
    const path = pathOf(petById)
    const { view } = await mountPath(path)
    expect(pressed(view)).toEqual(['GET'])

    await view.setProps({ method: 'delete' })
    expect(pressed(view)).toEqual(['DELETE'])
    expect(view.get('[data-testid="summary"]').text()).toBe('Deletes a pet')

    await view.setProps({ method: undefined })
    expect(pressed(view)).toEqual(['GET'])
  })

  it('keeps the method it opened with when the specification is reloaded with an earlier method', async () => {
    const path = pathOf('/pet')
    const { view } = await mountPath(path)
    expect(pressed(view)).toEqual(['POST'])

    const withGet = { ...path, operations: [{ ...path.operations![0]!, method: 'get' }, ...path.operations!] }
    await view.setProps({ path: withGet })

    expect(pressed(view)).toEqual(['POST'])
  })

  it('shows the requests, failures and last request of the selected method', async () => {
    const path = pathOf(petById, { get: [12, 3, 1652235690], delete: [0, 0, 0] })
    const { view } = await mountPath(path)

    const numbers = view.get('[data-testid="method-numbers"]')
    expect(numbers.get('[data-testid="method-requests"]').text()).toBe('12')
    expect(numbers.get('[data-testid="method-failed"]').text()).toBe('3')
    expect(numbers.get('[data-testid="method-failed"]').classes()).toContain('num-failure')
    expect(numbers.get('[data-testid="method-last"]').attributes('title')).toMatch(/^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/)

    await view.setProps({ method: 'delete' })
    expect(view.get('[data-testid="method-requests"]').text()).toBe('0')
    expect(view.get('[data-testid="method-requests"]').classes()).toContain('num-muted')
    expect(view.get('[data-testid="method-failed"]').classes()).not.toContain('num-failure')
    expect(view.get('[data-testid="method-last"]').text()).toBe('never')
  })

  it('shows the number of failures as text on the button of a method that has some', async () => {
    const { view } = await mountPath(pathOf(petById, { post: [5, 2, 1652235690], get: [3, 0, 1652235690] }))

    const failed = buttons(view)[1]!.get('[data-testid="button-failed"]')
    expect(failed.text()).toBe('2 failed')
    expect(failed.classes()).toContain('num-failure')
    expect(labels(view)).toEqual(['GET', 'POST 2 failed', 'DELETE'])
  })

  it('shows nothing on the button of a method without failures', async () => {
    const { view } = await mountPath(pathOf(petById, { get: [3, 0, 1652235690] }))

    expect(view.findAll('[data-testid="button-failed"]')).toHaveLength(0)
  })

  it('shows the requests of the method, mounted again for each method', async () => {
    const { view } = await mountPath(pathOf(petById))
    const requests = view.get('[data-testid="requests-stub"]')
    expect(requests.attributes('data-method')).toBe('GET')
    expect(requests.text()).toBe('Requests for GET')

    await view.setProps({ method: 'post' })

    const another = view.get('[data-testid="requests-stub"]')
    expect(another.attributes('data-method')).toBe('POST')
    expect(another.text()).toBe('Requests for POST')
    expect(another.element).not.toBe(requests.element)
  })

  it('marks a deprecated method and a deprecated path', async () => {
    const { view } = await mountPath(pathOf('/pet'))

    expect(view.get('[data-testid="path-deprecated"]').text()).toContain('deprecated')
    expect(buttons(view)[0]!.find('.bi-exclamation-triangle-fill').exists()).toBe(true)
  })

  it('marks no path as deprecated while a method is not', async () => {
    const { view } = await mountPath(pathOf(petById))

    expect(view.find('[data-testid="path-deprecated"]').exists()).toBe(false)
  })

  it('says so for a path without operations', async () => {
    const empty = { path: '/empty', summary: '', description: '', status: 'valid' } as HttpPath
    const { view } = await mountPath(empty)

    expect(view.find('[role="group"]').exists()).toBe(false)
    expect(view.text()).toContain('This path has no operations.')
  })

  it('shows the errors of the path and of its methods', async () => {
    const path = pathOf(petById)
    const post = path.operations!.find(o => o.method === 'post')!
    post.status = 'invalid'
    post.errors = [{ name: 'schema', message: 'response of POST has no schema' }]
    const { view } = await mountPath(path)

    expect(view.get('.service-errors').text()).toContain('response of POST has no schema')
    expect(buttons(view)[1]!.get('[data-testid="button-invalid"]').text()).toBe('invalid')
    expect(buttons(view)[1]!.attributes('title')).toBe('response of POST has no schema')
    expect(buttons(view)[0]!.find('[data-testid="button-invalid"]').exists()).toBe(false)
    expect(labels(view)).toEqual(['GET', 'POST invalid', 'DELETE'])
  })

  it('shows the operation id of the selected method in its description', async () => {
    const { view } = await mountPath(pathOf('/books', {}, 'Books API'), 'post', 'Books API')

    expect(operationId(view)).toBe('addBook')
  })

  it('shows the badge of an active override on the button and in the description of its method', async () => {
    const long = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
    const path = pathOf(long)
    path.operations![0]!.override = { statusCode: 503, delay: 2000, since: '2023-02-14T10:30:00+01:00' } as HttpOverride
    const { view } = await mountPath(path)

    expect(buttons(view)[0]!.text()).toContain('override')
    expect(view.get('[data-testid="override-badge"]').text()).toBe('override')
  })

  // The override form is part of the operation. A load of the operations must not mount the form again, or
  // what the user typed would be lost.
  it('keeps an open override form with what is typed when the operations are loaded again', async () => {
    const long = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
    const mock = api.apps.find(a => a.name === 'Swagger Petstore')!.paths.find(p => p.path === long)!.operations
    const operations = mock.map(o => ({ ...o, override: undefined })) as unknown as HttpOperation[]
    let answer = () => json(operations)
    answerOperationsWith(() => answer())
    const { view } = await mountPath(pathOf(long))
    await view.get('button[aria-controls]').trigger('click')
    await view.get('#override-delay').setValue('42')

    answer = () => json(operations.map(o => ({ ...o, responses: [...o.responses!, { statusCode: '4XX' }] })))
    await refreshAll()

    const options = view.get('#override-status').findAll('option').map(o => o.text())
    expect(options).toContain('4XX')
    expect((view.get('#override-delay').element as HTMLInputElement).value).toBe('42')
  })

  describe('while the operations load', () => {
    it('says so, without a flash: the text appears with a delay of the style', async () => {
      answerOperationsWith(() => new Promise(() => {}))

      const { view } = await mountPath(pathOf(petById))

      expect(view.get('[role="status"]').text()).toBe('Loading the operations of "/pet/{petId}"...')
      expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)
      expect(labels(view)).toEqual(['GET', 'POST', 'DELETE'])
    })
  })

  describe('when loading fails', () => {
    it('says what could not be loaded and why, and shows no operation', async () => {
      answerOperationsWith(fails)

      const { view } = await mountPath(pathOf(petById))

      const alert = view.get('[role="alert"]')
      expect(alert.get('h3').text()).toBe('The operations of "/pet/{petId}" could not be loaded')
      expect(alert.text()).toContain('Internal Server Error: boom')
      expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)
      expect(view.find('[role="status"]').exists()).toBe(false)
    })

    it('loads again with Try again and shows the operation when it works', async () => {
      let answer = fails
      const requests = answerOperationsWith(() => answer())
      const { view } = await mountPath(pathOf(petById))
      expect(requests()).toBe(1)
      answer = () => Promise.resolve(new Response(JSON.stringify(api.apps.find(a => a.name === 'Swagger Petstore')!.paths.find(p => p.path === petById)!.operations), { headers: { 'content-type': 'application/json' } }))

      await view.get('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(requests()).toBe(2)
      expect(view.find('[role="alert"]').exists()).toBe(false)
      expect(view.get('[data-testid="summary"]').text()).toBe('Returns a single pet')
    })

    it('keeps the operation of the last load above the failure of a reload', async () => {
      let answer: () => Promise<Response> = () => Promise.resolve(new Response(JSON.stringify(api.apps.find(a => a.name === 'Swagger Petstore')!.paths.find(p => p.path === petById)!.operations), { headers: { 'content-type': 'application/json' } }))
      answerOperationsWith(() => answer())
      const { view } = await mountPath(pathOf(petById))
      expect(view.get('[data-testid="summary"]').text()).toBe('Returns a single pet')
      answer = fails

      // the override form reloads the operations after a change
      view.getComponent({ name: 'HttpOperation' }).vm.$emit('changed')
      await flushPromises()

      expect(view.get('[role="alert"]').text()).toContain('What is shown below is the data of the last successful load.')
      expect(view.get('[data-testid="summary"]').text()).toBe('Returns a single pet')
    })
  })

  describe('when the answer has no operation for the method', () => {
    it('says so with Try again instead of showing nothing', async () => {
      const requests = answerOperationsWith(answersNothing)

      const { view } = await mountPath(pathOf(petById))

      const alert = view.get('[role="alert"]')
      expect(alert.get('h3').text()).toBe('GET /pet/{petId} could not be shown')
      expect(alert.text()).toContain('The specification may have changed.')
      expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)

      await alert.get('button').trigger('click')
      expect(requests()).toBe(2)
    })

    it('does not say so for a path without operations', async () => {
      answerOperationsWith(answersNothing)
      const empty = { path: '/empty', summary: '', description: '', status: 'valid' } as HttpPath

      const { view } = await mountPath(empty)

      expect(view.find('[role="alert"]').exists()).toBe(false)
      expect(view.text()).toContain('This path has no operations.')
    })
  })
})
