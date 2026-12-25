import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { clusters, events as kafkaEvents } from '../../e2e/mocks/kafka'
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

// The part of the operation `serviceKafka` that tells whether a topic exists, which the views of a
// rejected message ask (`useKafkaMessageEvent`), and the servers of the cluster.
function answerService(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/kafka\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  return decodeURIComponent(name) === clusters[0].name ? json({ name: clusters[0].name, topics: clusters[0].topics, servers: clusters[0].servers }) : notFound()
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

// `events` can be overridden to inject data the mock doesn't have.
export function stubDashboardFetch(events: MockEvent[] = kafkaEvents) {
  stubFetch(events, url => answerService(url) ?? answerChannel(url) ?? answerRecord(url) ?? answerTopic(url))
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

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw) {
  return mountWithRoutes(routes, component, props, location)
}
