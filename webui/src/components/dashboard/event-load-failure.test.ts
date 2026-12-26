import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { answerBefore } from '@/test-support/dashboard-api'
import {
  loadJobDashboard, loadKafkaDashboard, loadLdapDashboard, loadMailDashboard, loadMqttDashboard,
  loadWebsocketDashboard, resetDashboard,
} from '@/test-support/dashboard-lifecycle'
import { tabNames } from '@/test-support/dom-queries'

// How every view of an event tells a failed load from a missing event: panels and full views of Kafka,
// MQTT, WebSocket, LDAP, mail and jobs. The HTTP request has its own tests (RequestDetailPanel, Request).
// The components run over the stubbed fetch of the mock dashboard API, so the wiring from the answer
// of Mokapi to the text on screen is part of the test.

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers of a message or request need source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
// the validation errors of a WebSocket message pull in ace and the connection
vi.mock('@/components/dashboard/SchemaExpand.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SchemaValidate.vue', () => ({ default: { render: () => null } }))

interface Expected {
  // an event that exists, and a text that its view shows when it is loaded
  id: string
  shows: string
  // the subject of the heading "<subject> could not be loaded"
  subject: string
  // the heading for a missing event
  notFound: string
  // the request that the view makes for `id`, if it is not the event
  endpoint?: (id: string) => string
}

const eventEndpoint = (id: string) => `/api/events/${id}`

// `load` resets the module graph, so the component is imported after it, in `mount`. `prepare` hides the
// protocol's test API, so the views of all protocols fit into one table.
function viewOf<Api>(
  name: string,
  load: () => Promise<Api>,
  mount: (api: Api, id: string) => Promise<{ wrapper: VueWrapper }>,
  expected: Expected,
) {
  const prepare = async () => {
    const api = await load()
    return async (id: string) => (await mount(api, id)).wrapper
  }
  return { name, prepare, expected }
}

const panels = [
  viewOf('Kafka message panel', loadKafkaDashboard,
    async (api, messageId) => api.mountAt((await import('./kafka/log/KafkaMessageDetailPanel.vue')).default,
      { messageId }, { name: 'kafkaServiceLog', params: { service: 'Kafka World' } }),
    { id: '5d549ffe-97cd-477d-8db6-27ed4963c08d', shows: 'GGOEWXXX0827', subject: 'Kafka message', notFound: 'Kafka message not found' }),
  viewOf('Kafka request panel', loadKafkaDashboard,
    async (api, requestId) => api.mountAt((await import('./kafka/log/KafkaRequestDetailPanel.vue')).default,
      { service: 'Kafka World', requestId }, { name: 'kafkaClient', params: { service: 'Kafka World', clientId: 'consumer' } }),
    { id: 'b0000000-0000-4000-8000-000000000011', shows: 'JoinGroup', subject: 'Kafka request', notFound: 'Kafka request not found' }),
  viewOf('MQTT message panel', loadMqttDashboard,
    async (api, messageId) => api.mountAt((await import('./mqtt/log/MqttMessageDetailPanel.vue')).default,
      { messageId }, { name: 'mqttServiceLog', params: { service: api.clusters[0].name } }),
    { id: '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8', shows: 'home/livingroom/temperature', subject: 'MQTT message', notFound: 'MQTT message not found' }),
  viewOf('MQTT request panel', loadMqttDashboard,
    async (api, requestId) => api.mountAt((await import('./mqtt/log/MqttRequestDetailPanel.vue')).default,
      { service: api.clusters[0].name, requestId }, { name: 'mqttClient', params: { service: api.clusters[0].name, clientId: 'mqtt-client-2' } }),
    { id: '93834ead-6c61-47eb-8068-c269fb3f606b', shows: 'sensors/123/data', subject: 'MQTT request', notFound: 'MQTT request not found' }),
  viewOf('WebSocket message panel', loadWebsocketDashboard,
    async (api, messageId) => api.mountAt((await import('./websocket/log/WebsocketMessageDetailPanel.vue')).default,
      { messageId }, { name: 'websocketServiceLog', params: { service: api.services[0].name } }),
    { id: 'a1b2c3d4-0001-4d2d-a1b4-f022aeddeaf8', shows: 'Hello, world!', subject: 'WebSocket message', notFound: 'WebSocket message not found' }),
  viewOf('WebSocket event panel', loadWebsocketDashboard,
    async (api, eventId) => api.mountAt((await import('./websocket/log/WebsocketEventDetailPanel.vue')).default,
      { service: api.services[0], eventId }, { name: 'websocketClient', params: { service: api.services[0].name, id: 'b4788220-b169-483c-8406-498fbeb482fd' } }),
    { id: '9ab700fa-0002-4c32-9c53-8cd3926dacc4', shows: '/chats/1234', subject: 'WebSocket event', notFound: 'WebSocket event not found' }),
  viewOf('LDAP request panel', loadLdapDashboard,
    async (api, requestId) => api.mountAt((await import('./ldap/log/LdapRequestDetailPanel.vue')).default,
      { requestId }, { name: 'ldapServiceLog', params: { service: 'LDAP Testserver' } }),
    { id: 'a1289b9b-aff7-4c53-92a0-808c7ce7d907', shows: 'dc=mokapi,dc=io', subject: 'LDAP request', notFound: 'LDAP request not found' }),
  viewOf('mail panel', loadMailDashboard,
    async (api, eventId) => api.mountAt((await import('./mail/log/MailDetailPanel.vue')).default, { eventId }),
    { id: '273cd167-f5a5-4da1-969e-d44213686491', shows: 'A test mail', subject: 'Mail', notFound: 'Mail not found' }),
  viewOf('job panel', loadJobDashboard,
    async (api, eventId) => api.mountAt((await import('./job/log/JobDetailPanel.vue')).default, { eventId }),
    { id: '7001', shows: 'sync started', subject: 'Job', notFound: 'Job not found' }),
]

const fullViews = [
  viewOf('Kafka message view', loadKafkaDashboard,
    async (api, id) => api.mountAt((await import('./kafka/Message.vue')).default, {}, { name: 'kafkaMessage', params: { id } }),
    { id: '5d549ffe-97cd-477d-8db6-27ed4963c08d', shows: 'GGOEWXXX0827', subject: 'Kafka message', notFound: 'Kafka message not found' }),
  viewOf('Kafka request view', loadKafkaDashboard,
    async (api, id) => api.mountAt((await import('./kafka/Request.vue')).default, {}, { name: 'kafkaRequest', params: { service: 'Kafka World', id } }),
    { id: 'b0000000-0000-4000-8000-000000000011', shows: 'JoinGroup', subject: 'Kafka request', notFound: 'Kafka request not found' }),
  viewOf('MQTT message view', loadMqttDashboard,
    async (api, id) => api.mountAt((await import('./mqtt/Message.vue')).default, {}, { name: 'mqttMessage', params: { id } }),
    { id: '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8', shows: 'home/livingroom/temperature', subject: 'MQTT message', notFound: 'MQTT message not found' }),
  viewOf('MQTT request view', loadMqttDashboard,
    async (api, id) => api.mountAt((await import('./mqtt/MqttRequest.vue')).default, {}, { name: 'mqttRequest', params: { service: api.clusters[0].name, id } }),
    { id: '93834ead-6c61-47eb-8068-c269fb3f606b', shows: 'sensors/123/data', subject: 'MQTT request', notFound: 'MQTT request not found' }),
  viewOf('WebSocket message view', loadWebsocketDashboard,
    async (api, id) => api.mountAt((await import('./websocket/Message.vue')).default, {}, { name: 'websocketMessage', params: { id } }),
    { id: 'a1b2c3d4-0001-4d2d-a1b4-f022aeddeaf8', shows: 'Hello, world!', subject: 'WebSocket message', notFound: 'WebSocket message not found' }),
  viewOf('WebSocket event view', loadWebsocketDashboard,
    async (api, id) => api.mountAt((await import('./websocket/WebsocketEvent.vue')).default, { service: api.services[0] },
      { name: 'websocketEvent', params: { service: api.services[0].name, id } }),
    { id: '9ab700fa-0002-4c32-9c53-8cd3926dacc4', shows: '/chats/1234', subject: 'WebSocket event', notFound: 'WebSocket event not found' }),
  viewOf('LDAP request view', loadLdapDashboard,
    async (api, id) => api.mountAt((await import('./ldap/Request.vue')).default, {}, { name: 'ldapRequest', params: { id } }),
    { id: 'a1289b9b-aff7-4c53-92a0-808c7ce7d907', shows: 'dc=mokapi,dc=io', subject: 'LDAP request', notFound: 'LDAP request not found' }),
  viewOf('job view', loadJobDashboard,
    async (api, id) => api.mountAt((await import('./job/Job.vue')).default, {}, { name: 'job', params: { id } }),
    { id: '7001', shows: 'sync started', subject: 'Job', notFound: 'Job not found' }),
  viewOf('mail view', loadMailDashboard,
    async (api, id) => api.mountAt((await import('./mail/Mail.vue')).default, {}, { name: 'smtpMail', params: { id } }),
    { id: '20230223-084925.763-4196@mokapi.io', shows: 'A test mail', subject: 'Mail', notFound: 'Mail not found',
      endpoint: id => `/api/services/mail/messages/${id}` }),
]

const reason = 'the server is broken'
const unknownId = 'unknown'
const alertOf = (view: VueWrapper) => view.find('[role="alert"]')
const tryAgain = (view: VueWrapper) => view.findAll('button').find(b => b.text() === 'Try again')

const mounted: VueWrapper[] = []
afterEach(() => {
  mounted.splice(0).forEach(view => view.unmount())
  resetDashboard()
})

describe.each([...panels, ...fullViews])('$name', ({ prepare, expected }) => {
  const endpoint = expected.endpoint ?? eventEndpoint

  async function mountView(id: string) {
    const view = await (await prepare())(id)
    mounted.push(view)
    return view
  }

  // the stubbed fetch of the mock API is in place when `prepare` returns, `answerBefore` goes in front of it
  async function mountFailing(failing: () => boolean) {
    const mountAt = await prepare()
    answerBefore(url => failing() && url.pathname === endpoint(expected.id) ? new Response(reason, { status: 500 }) : undefined)
    const view = await mountAt(expected.id)
    mounted.push(view)
    return view
  }

  it('shows the event when it loads', async () => {
    const view = await mountView(expected.id)

    expect(view.text()).toContain(expected.shows)
    expect(alertOf(view).exists()).toBe(false)
  })

  it('says that the event could not be loaded, with the reason of Mokapi, if the answer is a 500', async () => {
    const view = await mountFailing(() => true)

    const alert = alertOf(view)
    expect(alert.get('h3').text()).toBe(`${expected.subject} could not be loaded`)
    expect(alert.text()).toContain(reason)
    expect(view.text()).not.toContain('not found')
    expect(view.text()).not.toContain(expected.shows)
  })

  it('loads the event again with Try again', async () => {
    let failing = true
    const view = await mountFailing(() => failing)

    failing = false
    await tryAgain(view)!.trigger('click')
    await flushPromises()

    expect(alertOf(view).exists()).toBe(false)
    expect(view.text()).toContain(expected.shows)
  })

  it('says that the event is not found if the answer is a 404', async () => {
    const view = await mountView(unknownId)

    expect(view.text()).toContain(expected.notFound)
    expect(alertOf(view).exists()).toBe(false)
    expect(tryAgain(view)).toBeUndefined()
  })
})

// The log and the full view load the event again on their own. A mail is not reloaded, so its view has no failed reload. A reload that fails keeps what is shown, the notice sits above it.
describe.each([...panels, ...fullViews.filter(view => view.name !== 'mail view')])('$name, a failed reload', ({ prepare, expected }) => {
  const endpoint = expected.endpoint ?? eventEndpoint

  async function mountLoaded(failing: () => boolean) {
    const mountAt = await prepare()
    answerBefore(url => failing() && url.pathname === endpoint(expected.id) ? new Response(reason, { status: 500 }) : undefined)
    const view = await mountAt(expected.id)
    mounted.push(view)
    return view
  }

  async function reload() {
    (await import('@/composables/refresh-manager')).useRefreshManager().refreshAll()
    await flushPromises()
  }

  it('keeps the event below the notice', async () => {
    let failing = false
    const view = await mountLoaded(() => failing)
    expect(view.text()).toContain(expected.shows)

    failing = true
    await reload()

    const alert = alertOf(view)
    expect(alert.get('h3').text()).toBe(`${expected.subject} could not be loaded`)
    expect(alert.text()).toContain(reason)
    expect(view.text()).toContain(expected.shows)
    expect(view.text()).not.toContain('not found')
  })

  it('drops the notice when Try again loads the event', async () => {
    let failing = false
    const view = await mountLoaded(() => failing)
    failing = true
    await reload()

    failing = false
    await tryAgain(view)!.trigger('click')
    await flushPromises()

    expect(alertOf(view).exists()).toBe(false)
    expect(view.text()).toContain(expected.shows)
  })
})

describe('job view, a run that is gone', () => {
  it('says so like the other views, with the note on the event store and without a card', async () => {
    const api = await loadJobDashboard()
    const { wrapper } = await api.mountAt((await import('./job/Job.vue')).default, {}, { name: 'job', params: { id: unknownId } })
    mounted.push(wrapper)

    expect(wrapper.get('h3').text()).toBe('Job not found')
    expect(wrapper.text()).toContain('Mokapi keeps only the latest events')
    expect(wrapper.find('.card').exists()).toBe(false)
  })
})

describe('mail panel, the content of the mail', () => {
  const mail = { event: '273cd167-f5a5-4da1-969e-d44213686491', messageId: '20230223-084925.763-4196@mokapi.io' }
  const goneMail = { event: 'a1000000-0000-4000-8000-000000000006' }
  const mailEndpoint = `/api/services/mail/messages/${mail.messageId}`

  async function mountPanel(eventId: string, failing: () => boolean = () => false) {
    const api = await loadMailDashboard()
    answerBefore(url => failing() && url.pathname === mailEndpoint ? new Response(reason, { status: 500 }) : undefined)
    const { wrapper } = await api.mountAt((await import('./mail/log/MailDetailPanel.vue')).default, { eventId })
    mounted.push(wrapper)
    return wrapper
  }

  it('says that the mail could not be loaded and keeps the facts of the event, if the answer is a 500', async () => {
    const panel = await mountPanel(mail.event, () => true)

    const alert = alertOf(panel)
    expect(alert.get('h3').text()).toBe('Mail content could not be loaded')
    expect(alert.text()).toContain(reason)
    expect(panel.text()).toContain('A test mail')
    expect(panel.text()).toContain('alice@mokapi.io')
    expect(panel.text()).not.toContain('Mail content is no longer available')
    expect(panel.text()).not.toContain('not found')
  })

  it('loads the mail again with Try again', async () => {
    let failing = true
    const panel = await mountPanel(mail.event, () => failing)

    failing = false
    await tryAgain(panel)!.trigger('click')
    await flushPromises()

    expect(alertOf(panel).exists()).toBe(false)
    expect(panel.text()).not.toContain('Mail content is no longer available')
    expect(tabNames(panel)).toContain('Attachments')
  })

  it('says that the content is no longer available, without an alert, if the answer is a 404', async () => {
    const panel = await mountPanel(goneMail.event)

    expect(panel.text()).toContain('Mail content is no longer available')
    expect(alertOf(panel).exists()).toBe(false)
    expect(tryAgain(panel)).toBeUndefined()
  })
})
