import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Component } from 'vue'
import { tableRows } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

// The list of services on the page of a protocol (/dashboard/http, /dashboard/kafka, ...)

type Api = typeof import('@/test-support/dashboard-api')
let api: Api

const routes = [
  'httpService', 'kafkaService', 'mqttService', 'websocketService', 'mailService', 'ldapService',
].map(name => ({ path: `/${name}/:service`, name }))

interface Case {
  type: string
  title: string
  import: () => Promise<{ default: Component }>
  columns: string[]
  // the metrics of a service with traffic, with one failure where the protocol counts them
  busy: Record<string, number>
  // the cells after the description: count, failures if any
  counts: string[]
  lastTitle: string
}

const cases: Case[] = [
  {
    type: 'http', title: 'HTTP APIs', import: () => import('./http/HttpServicesCard.vue'),
    columns: ['Name', 'Description', 'Requests', 'Failed', 'Last'],
    busy: { requests_total: 9, requests_errors_total: 2, request_timestamp: 1_700_000_000 }, counts: ['9', '2'],
    lastTitle: 'Time of the last request',
  },
  {
    type: 'websocket', title: 'Websocket Services', import: () => import('./websocket/WebsocketServicesCard.vue'),
    columns: ['Name', 'Description', 'Messages', 'Failed', 'Last'],
    busy: { messages_total: 9, messages_error_total: 2, message_timestamp: 1_700_000_000 }, counts: ['9', '2'],
    lastTitle: 'Time of the last message',
  },
  {
    type: 'kafka', title: 'Kafka Clusters', import: () => import('./kafka/KafkaServicesCard.vue'),
    columns: ['Name', 'Description', 'Messages', 'Last'],
    busy: { messages_total: 9, message_timestamp: 1_700_000_000 }, counts: ['9'],
    lastTitle: 'Time of the last message',
  },
  {
    type: 'mqtt', title: 'MQTT Clusters', import: () => import('./mqtt/MqttServicesCard.vue'),
    columns: ['Name', 'Description', 'Messages', 'Last'],
    busy: { messages_total: 9, message_timestamp: 1_700_000_000 }, counts: ['9'],
    lastTitle: 'Time of the last message',
  },
  {
    type: 'mail', title: 'Mail Servers', import: () => import('./mail/MailServicesCard.vue'),
    columns: ['Name', 'Description', 'Messages', 'Last'],
    busy: { mails_total: 9, mail_timestamp: 1_700_000_000 }, counts: ['9'],
    lastTitle: 'Time of the last mail',
  },
  {
    type: 'ldap', title: 'LDAP Servers', import: () => import('./ldap/LdapServicesCard.vue'),
    columns: ['Name', 'Description', 'Requests', 'Last'],
    busy: { requests_total: 9, request_timestamp: 1_700_000_000 }, counts: ['9'],
    lastTitle: 'Time of the last request',
  },
]

async function mountList(subject: Case) {
  const busy = { name: 'Busy', description: 'Has traffic', type: subject.type, metrics: subject.busy }
  const quiet = {
    name: 'Quiet', description: 'Has none', type: subject.type,
    metrics: Object.fromEntries(Object.keys(subject.busy).map(key => [key, 0])),
  }
  const { json, notFound } = api
  api.stubFetch([], url => url.pathname === '/api/services' ? json([quiet, busy]) : notFound())
  const Card = (await subject.import()).default
  return api.mountWithRoutes(api.viewlessRoutes(routes), Card, {}, '/')
}

describe.each(cases)('$title', subject => {
  beforeEach(async () => {
    vi.resetModules()
    api = await import('@/test-support/dashboard-api')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    localStorage.clear()
  })

  it('is a flat list with a heading of its own, no card', async () => {
    const { wrapper } = await mountList(subject)

    expect(wrapper.find('.card').exists()).toBe(false)
    expect(wrapper.get('h2').text()).toBe(subject.title)
    expect(wrapper.get('table').attributes('aria-labelledby')).toBe(wrapper.get('h2').attributes('id'))
  })

  it(`has the columns ${subject.columns.join(', ')}`, async () => {
    const { wrapper } = await mountList(subject)

    expect(wrapper.findAll('th').map(th => th.text())).toEqual(subject.columns)
    expect(wrapper.findAll('th').find(th => th.text() === 'Last')!.attributes('title')).toBe(subject.lastTitle)
  })

  it('lists the services from A to Z with their counts and the time of the last activity', async () => {
    const { wrapper } = await mountList(subject)

    const [busy, quiet] = tableRows(wrapper.get('table').element)
    expect(busy.slice(0, 2)).toEqual(['Busy', 'Has traffic'])
    expect(busy.slice(2, -1)).toEqual(subject.counts)
    expect(busy[busy.length - 1]).toMatch(/\d{4}-\d{2}-\d{2}/)
    expect(quiet.slice(2)).toEqual([...subject.counts.map(() => '0'), 'never'])
  })

  it('right-aligns the numbers, mutes zeros and never', async () => {
    const { wrapper } = await mountList(subject)

    const numeric = subject.columns.length - 2
    expect(wrapper.findAll('th.num')).toHaveLength(numeric)
    const [busy, quiet] = wrapper.findAll('tbody tr').map(row => row.findAll('td').slice(2))
    expect(busy.every(td => td.classes().includes('num'))).toBe(true)
    expect(busy.slice(0, -1).some(td => td.classes().includes('num-muted'))).toBe(false)
    expect(quiet.every(td => td.classes().includes('num-muted'))).toBe(true)
  })
})

describe.each(cases.filter(c => c.counts.length === 2))('$title: failures', subject => {
  beforeEach(async () => {
    vi.resetModules()
    api = await import('@/test-support/dashboard-api')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('shows them in the error color, only above zero', async () => {
    const { wrapper } = await mountList(subject)

    const [busy, quiet] = wrapper.findAll('tbody tr').map(row => row.findAll('td')[3])
    expect(busy.classes()).toContain('num-failure')
    expect(quiet.classes()).not.toContain('num-failure')
  })
})
