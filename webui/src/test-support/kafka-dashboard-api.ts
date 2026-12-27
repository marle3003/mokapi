import type { Component } from 'vue'
import type { RouteLocationRaw, RouterHistory } from 'vue-router'
import { clusters, events as kafkaEvents, getChannelInfo } from '../../e2e/mocks/kafka'
import { getInfo } from '../../e2e/mocks/helpers'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The Kafka data of the mock dashboard API (e2e/mocks/kafka.ts) for component tests.
export { clusters, kafkaEvents as events }

// Same answer as the operation `kafkaChannel` of e2e/mocks/kafka.ts, but without `metrics`; keep it
// in line with it. The message views need the channel for Key Type, Content Type and the value
// (`getKafkaChannel` in composables/dashboard.backend.ts). The mock handler isn't exported.
function answerChannel(url: URL) {
  const topicName = url.pathname.match(/^\/api\/services\/kafka\/[^/]+\/channels\/([^/]+)$/)?.[1]
  if (!topicName) {
    return undefined
  }
  const topic = clusters[0].topics.find(t => t.name === decodeURIComponent(topicName))
  if (!topic) {
    return notFound()
  }
  return json(Object.fromEntries(Object.entries(topic).filter(([key]) => key !== 'partitions')))
}

// The operation `serviceKafka` of e2e/mocks/kafka.ts (that handler isn't exported, `getChannelInfo` is): the topics without the
// instances of a template, which the topics list on their own, and the info of the lists of the service. Keep it in line with it.
function answerService(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/kafka\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  if (decodeURIComponent(name) !== clusters[0].name) {
    return notFound()
  }
  const cluster = clusters[0]
  const topics = cluster.topics.filter(x => !cluster.topics.some(y => y.instances && y.instances.find(z => z.name === x.name)))
  return json({
    name: cluster.name,
    description: cluster.description,
    version: cluster.version,
    contact: cluster.contact,
    servers: cluster.servers,
    topics: topics.map(getChannelInfo),
    groups: cluster.groups.map(g => ({ name: g.name, generation: g.generation, state: g.state, protocol: g.protocol, members: g.members.length, metrics: g.metrics })),
    clients: cluster.clients.map(c => ({ clientId: c.clientId, address: c.address, software: c.software })),
    configs: cluster.configs.map(c => ({ id: c.id, url: c.url, provider: c.provider, time: c.time })),
  })
}

// The operations `kafkaGroup` and `kafkaClient` of e2e/mocks/kafka.ts: the record, a 404 for a name the
// cluster doesn't know (the real API answers like that).
function answerRecord(url: URL) {
  const [, kind, name] = url.pathname.match(/^\/api\/services\/kafka\/[^/]+\/(groups|clients)\/([^/]+)$/) ?? []
  if (!kind) {
    return undefined
  }
  const record = kind === 'groups'
    ? clusters[0].groups.find(g => g.name === decodeURIComponent(name))
    : clusters[0].clients.find(c => c.clientId === decodeURIComponent(name))
  return record ? json(record) : notFound()
}

// The operation `kafkaTopic` of e2e/mocks/kafka.ts: the topic with its partitions and the groups that
// read it (without the metrics of the groups, the views don't show them).
function answerTopic(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/kafka\/[^/]+\/topics\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  const topic = clusters[0].topics.find(t => t.name === decodeURIComponent(name))
  if (!topic || topic.instances) {
    return notFound()
  }
  const groups = clusters[0].groups.filter(g => g.topics.includes(topic.name))
    .map(g => ({ name: g.name, generation: g.generation, state: g.state, protocol: g.protocol, members: g.members.length, metrics: g.metrics }))
  return json({ ...topic, groups })
}

// The clusters of the operation `services` of e2e/mocks/dashboard.ts for `type=kafka`, with their info only: the log of
// all clusters needs their names for the filter Cluster. Keep it in line with that operation.
function answerServices(url: URL) {
  return url.pathname === '/api/services' && url.searchParams.get('type') === 'kafka'
    ? json(clusters.map(cluster => getInfo(cluster, 'kafka')))
    : undefined
}

// `events` can be overridden to inject data the mock doesn't have.
export function stubDashboardFetch(events: MockEvent[] = kafkaEvents) {
  stubFetch(events, url => answerServices(url) ?? answerService(url) ?? answerChannel(url) ?? answerRecord(url) ?? answerTopic(url))
}

// The routes the Kafka views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/kafka/service/:service', name: 'kafkaService' },
  { path: '/kafka/log/:service', name: 'kafkaServiceLog' },
  { path: '/kafka/service/:service/servers/:server', name: 'kafkaServer' },
  { path: '/kafka/service/:service/topics/:topic', name: 'kafkaTopic' },
  { path: '/kafka/service/:service/groups/:group', name: 'kafkaGroup' },
  { path: '/kafka/service/:service/groups/:group/:member', name: 'kafkaGroupMember' },
  { path: '/kafka/messages/:id', name: 'kafkaMessage' },
  { path: '/kafka/service/:service/requests/:id', name: 'kafkaRequest' },
  { path: '/kafka/service/:service/clients/:clientId', name: 'kafkaClient' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw, attached = false, history?: RouterHistory) {
  return mountWithRoutes(routes, component, props, location, attached, history)
}
