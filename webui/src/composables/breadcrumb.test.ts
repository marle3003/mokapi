import { afterEach, describe, expect, it } from 'vitest'
import { useDashboard } from './dashboard'
import { configLabel, eventBreadcrumb, outsideServiceBreadcrumb, httpOperationRoute, httpPathRoute, httpServiceRoute, httpWebhookRoute, httpWebhooksRoute, logLabel, protocolBreadcrumb, serviceBreadcrumb } from './breadcrumb'

const noService = { name: 'x', params: {} }
const inService = (service: string) => ({ name: 'x', params: { service } })

describe('protocolBreadcrumb', () => {
  it.each([
    ['http', 'HTTP'], ['kafka', 'Kafka'], ['mqtt', 'MQTT'],
    ['websocket', 'Websocket'], ['mail', 'Mail'], ['ldap', 'LDAP'],
  ] as const)('links %s to its protocol page', (type, text) => {
    expect(protocolBreadcrumb(type)).toEqual({ text, to: { name: type } })
  })
})

describe('logLabel', () => {
  it.each([
    ['http', 'Requests'], ['ldap', 'Requests'],
    ['kafka', 'Messages'], ['mqtt', 'Messages'], ['websocket', 'Messages'],
    ['mail', 'Mails'],
  ] as const)('is the label of the %s log', (type, label) => {
    expect(logLabel(type)).toBe(label)
  })
})

describe('serviceBreadcrumb', () => {
  it('is only the protocol while the service is not loaded', () => {
    expect(serviceBreadcrumb('http', undefined, { name: 'httpService', params: {} }))
      .toEqual([{ text: 'HTTP', to: { name: 'http' } }])
  })

  it('shows the service as text on the service overview', () => {
    expect(serviceBreadcrumb('http', 'Petstore', { name: 'httpService', params: { service: 'Petstore' } }))
      .toEqual([{ text: 'HTTP', to: { name: 'http' } }, { text: 'Petstore' }])
  })

  it('links the service on a sub view', () => {
    expect(serviceBreadcrumb('http', 'Petstore', { name: 'httpEndpoint', params: { service: 'Petstore' } }))
      .toEqual([
        { text: 'HTTP', to: { name: 'http' } },
        { text: 'Petstore', to: { name: 'httpService', params: { service: 'Petstore' } } },
      ])
  })

  it('links the Kafka crumb to the Kafka page, not to MQTT', () => {
    const [kafka] = serviceBreadcrumb('kafka', 'Orders', { name: 'kafkaService', params: {} })
    expect(kafka).toEqual({ text: 'Kafka', to: { name: 'kafka' } })
  })

  it.each([
    ['http', 'HTTP', 'Requests'], ['kafka', 'Kafka', 'Messages'], ['mqtt', 'MQTT', 'Messages'],
    ['websocket', 'Websocket', 'Messages'], ['mail', 'Mail', 'Mails'], ['ldap', 'LDAP', 'Requests'],
  ] as const)('adds the log label on the %s service log', (type, protocol, label) => {
    expect(serviceBreadcrumb(type, 'Svc', { name: `${type}ServiceLog`, params: { service: 'Svc' } }))
      .toEqual([
        { text: protocol, to: { name: type } },
        { text: 'Svc', to: { name: `${type}Service`, params: { service: 'Svc' } } },
        { text: label },
      ])
  })
})

describe('serviceBreadcrumb on the stream log', () => {
  it('adds Streaming after the linked service', () => {
    expect(serviceBreadcrumb('http', 'Chat API', { name: 'httpServiceStreams', params: { service: 'Chat API' } }))
      .toEqual([
        { text: 'HTTP', to: { name: 'http' } },
        { text: 'Chat API', to: { name: 'httpService', params: { service: 'Chat API' } } },
        { text: 'Streaming' },
      ])
  })

  describe('in the demo', () => {
    afterEach(() => useDashboard().setMode('live'))

    it('adds Streaming on the demo route and links the demo service', () => {
      useDashboard().setMode('demo')

      expect(serviceBreadcrumb('http', 'Petstore', { name: 'httpServiceStreams-demo', params: { service: 'Petstore' } }))
        .toEqual([
          { text: 'HTTP', to: { name: 'http-demo' } },
          { text: 'Petstore', to: { name: 'httpService-demo', params: { service: 'Petstore' } } },
          { text: 'Streaming' },
        ])
    })
  })
})

describe('route builders', () => {
  it('builds the service route', () => {
    expect(httpServiceRoute('Petstore')).toEqual({ name: 'httpService', params: { service: 'Petstore' } })
  })

  it('builds the path route from the path segments', () => {
    expect(httpPathRoute('Petstore', '/pet/{petId}'))
      .toEqual({ name: 'httpEndpoint', params: { service: 'Petstore', endpoint: ['pet', '{petId}'] } })
  })

  it('builds the operation route with the lower case method as last segment', () => {
    expect(httpOperationRoute('Petstore', '/pet/{petId}', 'GET'))
      .toEqual({ name: 'httpEndpoint', params: { service: 'Petstore', endpoint: ['pet', '{petId}', 'get'] } })
  })

  it('builds the webhook route with the lower case method', () => {
    expect(httpWebhookRoute('Petstore', 'newPet', 'POST'))
      .toEqual({ name: 'httpWebhook', params: { service: 'Petstore', webhook: 'newPet', method: 'post' } })
  })

  it('builds the webhook route without a method for a webhook that has no operations', () => {
    expect(httpWebhookRoute('Petstore', 'petSold'))
      .toEqual({ name: 'httpWebhook', params: { service: 'Petstore', webhook: 'petSold' } })
  })

  it('links the webhooks of a service to the Webhooks tab', () => {
    expect(httpWebhooksRoute('Petstore'))
      .toEqual({ name: 'httpService', params: { service: 'Petstore' }, hash: '#tab-webhooks' })
  })
})

describe('eventBreadcrumb', () => {
  it('HTTP: service, path, operation and type', () => {
    expect(eventBreadcrumb('http', { name: 'Petstore', path: '/pet/{petId}', method: 'GET' }, noService, 'Request'))
      .toEqual([
        { text: 'Petstore', to: httpServiceRoute('Petstore') },
        { text: '/pet/{petId}', to: httpPathRoute('Petstore', '/pet/{petId}') },
        { text: 'GET', to: httpOperationRoute('Petstore', '/pet/{petId}', 'GET') },
        { text: 'Request' },
      ])
  })

  it('HTTP webhook call: service, Webhooks, webhook, method and type', () => {
    const detail = httpWebhookRoute('Petstore', 'newPet', 'POST')
    expect(eventBreadcrumb('http', { name: 'Petstore', webhook: 'newPet', method: 'POST' }, noService, 'Request'))
      .toEqual([
        { text: 'Petstore', to: httpServiceRoute('Petstore') },
        { text: 'Webhooks', to: httpWebhooksRoute('Petstore') },
        { text: 'newPet', to: detail },
        { text: 'POST', to: detail },
        { text: 'Request' },
      ])
  })

  it('HTTP webhook call inside a service view: Webhooks, webhook, method and type', () => {
    expect(eventBreadcrumb('http', { name: 'Petstore', webhook: 'newPet', method: 'POST' }, inService('Petstore'), 'Request').map(i => i.text))
      .toEqual(['Webhooks', 'newPet', 'POST', 'Request'])
  })

  it('HTTP webhook call without method leaves out the operation', () => {
    expect(eventBreadcrumb('http', { name: 'Petstore', webhook: 'newPet' }, noService, 'Request').map(i => i.text))
      .toEqual(['Petstore', 'Webhooks', 'newPet', 'Request'])
  })

  it('HTTP without path and method: service and type', () => {
    expect(eventBreadcrumb('http', { name: 'Petstore' }, noService, 'Request'))
      .toEqual([{ text: 'Petstore', to: httpServiceRoute('Petstore') }, { text: 'Request' }])
  })

  it('HTTP with a path but no method leaves out the operation', () => {
    expect(eventBreadcrumb('http', { name: 'Petstore', path: '/pet' }, noService, 'Request').map(i => i.text))
      .toEqual(['Petstore', '/pet', 'Request'])
  })

  it('HTTP without name: only the type', () => {
    expect(eventBreadcrumb('http', { path: '/pet', method: 'GET' }, noService, 'Request'))
      .toEqual([{ text: 'Request' }])
  })

  it('Kafka message: service, topic and type', () => {
    expect(eventBreadcrumb('kafka', { name: 'Orders', topic: 'order-created' }, noService, 'Message'))
      .toEqual([
        { text: 'Orders', to: { name: 'kafkaService', params: { service: 'Orders' } } },
        { text: 'order-created', to: { name: 'kafkaTopic', params: { service: 'Orders', topic: 'order-created' } } },
        { text: 'Message' },
      ])
  })

  it('MQTT message: service, topic and type', () => {
    expect(eventBreadcrumb('mqtt', { name: 'Broker', topic: 'sensors/temp' }, noService, 'Message'))
      .toEqual([
        { text: 'Broker', to: { name: 'mqttService', params: { service: 'Broker' } } },
        { text: 'sensors/temp', to: { name: 'mqttTopic', params: { service: 'Broker', topic: 'sensors/temp' } } },
        { text: 'Message' },
      ])
  })

  it('Websocket message: service, channel and type', () => {
    expect(eventBreadcrumb('websocket', { name: 'Chat', channel: '/chat' }, noService, 'Message'))
      .toEqual([
        { text: 'Chat', to: { name: 'websocketService', params: { service: 'Chat' } } },
        { text: '/chat', to: { name: 'websocketChannel', params: { service: 'Chat', channel: '/chat' } } },
        { text: 'Message' },
      ])
  })

  it('Websocket event with channel: channel below the service and type Event', () => {
    expect(eventBreadcrumb('websocket', { name: 'Chat', channel: '/chat' }, inService('Chat'), 'Event'))
      .toEqual([
        { text: '/chat', to: { name: 'websocketChannel', params: { service: 'Chat', channel: '/chat' } } },
        { text: 'Event' },
      ])
  })

  it('Kafka request on a route with :service: no service again, no client level', () => {
    expect(eventBreadcrumb('kafka', { name: 'Orders', clientId: 'client-1' }, inService('Orders'), 'Request'))
      .toEqual([{ text: 'Request' }])
  })

  it('MQTT request on a route with :service: only the type', () => {
    expect(eventBreadcrumb('mqtt', { name: 'Broker', clientId: 'c1' }, inService('Broker'), 'Request'))
      .toEqual([{ text: 'Request' }])
  })

  it('Mail: service and type', () => {
    expect(eventBreadcrumb('mail', { name: 'Mail Server' }, noService, 'Mail'))
      .toEqual([{ text: 'Mail Server', to: { name: 'mailService', params: { service: 'Mail Server' } } }, { text: 'Mail' }])
  })

  it('LDAP: service and type', () => {
    expect(eventBreadcrumb('ldap', { name: 'Directory' }, noService, 'Request'))
      .toEqual([{ text: 'Directory', to: { name: 'ldapService', params: { service: 'Directory' } } }, { text: 'Request' }])
  })

  it('is only the type while the traits are empty', () => {
    expect(eventBreadcrumb('kafka', {}, noService, 'Message')).toEqual([{ text: 'Message' }])
  })
})

describe('outsideServiceBreadcrumb', () => {
  it.each([
    ['http', 'HTTP', 'Requests'], ['kafka', 'Kafka', 'Messages'], ['mqtt', 'MQTT', 'Messages'],
    ['websocket', 'Websocket', 'Messages'], ['mail', 'Mail', 'Mails'], ['ldap', 'LDAP', 'Requests'],
  ] as const)('%s log: protocol and log label', (type, protocol, label) => {
    expect(outsideServiceBreadcrumb({ name: `${type}Log` }))
      .toEqual([{ text: protocol, to: { name: type } }, { text: label }])
  })

  it('job: Jobs links to the job list', () => {
    expect(outsideServiceBreadcrumb({ name: 'job' })).toEqual([{ text: 'Jobs', to: { name: 'jobs' } }])
  })

  it.each(['dashboard', 'http', 'jobs', 'configs', 'config', 'faker', 'search', 'httpService'])('%s: no base', (name) => {
    expect(outsideServiceBreadcrumb({ name })).toEqual([])
  })
})

describe('configLabel', () => {
  it('shows a playground script with its URL', () => {
    expect(configLabel('playground:///orders.ts')).toBe('playground:/orders.ts')
  })

  it('is the file name', () => {
    expect(configLabel('file:///etc/mokapi/petstore.yml')).toBe('petstore.yml')
  })

  it('is the file name of a URL without path separator before it', () => {
    expect(configLabel('file://cron.js')).toBe('cron.js')
  })

  it('leaves out query and fragment', () => {
    expect(configLabel('https://example.com/specs/api.json?token=1#top')).toBe('api.json')
  })

  it('falls back to the full URL when there is no file name', () => {
    expect(configLabel('https://example.com/')).toBe('https://example.com/')
  })
})
