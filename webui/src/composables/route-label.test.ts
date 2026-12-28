import { describe, expect, it } from 'vitest'
import { routeLabel, routeMethod } from './route-label'

describe('routeLabel', () => {
  it('shows the path of an HTTP endpoint', () => {
    expect(routeLabel('httpEndpoint', { service: 'Swagger Petstore', endpoint: ['pet', '{petId}'] })).toBe('/pet/{petId}')
  })

  it('shows the path of an HTTP operation without its method', () => {
    expect(routeLabel('httpEndpoint', { service: 'Swagger Petstore', endpoint: ['pet', '{petId}', 'get'] })).toBe('/pet/{petId}')
  })

  it('keeps a path segment that only looks like a method when it is the only one', () => {
    expect(routeLabel('httpEndpoint', { service: 'Api', endpoint: ['get'] })).toBe('/get')
  })

  it('names an HTTP webhook after the webhook', () => {
    expect(routeLabel('httpWebhook', { service: 'Swagger Petstore', webhook: 'newPet', method: 'post' })).toBe('newPet')
  })

  it('names the request log of one service after the service', () => {
    expect(routeLabel('httpServiceLog', { service: 'Books API' })).toBe('Books API requests')
  })

  it('names the stream log of one service after the service', () => {
    expect(routeLabel('httpServiceStreams', { service: 'Chat API' })).toBe('Chat API streams')
  })

  it('treats a demo stream log like the live one', () => {
    expect(routeLabel('httpServiceStreams-demo', { service: 'Swagger Petstore' })).toBe('Swagger Petstore streams')
  })

  it('names the request log of all services "Requests"', () => {
    expect(routeLabel('httpLog', {})).toBe('Requests')
  })

  it('treats a demo request log like the live one', () => {
    expect(routeLabel('httpServiceLog-demo', { service: 'Books API' })).toBe('Books API requests')
    expect(routeLabel('httpLog-demo', {})).toBe('Requests')
  })

  it('names the message log of one cluster after the cluster', () => {
    expect(routeLabel('kafkaServiceLog', { service: 'Kafka World' })).toBe('Kafka World messages')
  })

  it('names the message log of all clusters "Messages"', () => {
    expect(routeLabel('kafkaLog', {})).toBe('Messages')
  })

  it('treats a demo message log like the live one', () => {
    expect(routeLabel('kafkaServiceLog-demo', { service: 'Kafka World' })).toBe('Kafka World messages')
    expect(routeLabel('kafkaLog-demo', {})).toBe('Messages')
  })

  it('names the message log of one MQTT cluster after the cluster', () => {
    expect(routeLabel('mqttServiceLog', { service: 'MQTT World' })).toBe('MQTT World messages')
  })

  it('names the message log of all MQTT clusters "Messages"', () => {
    expect(routeLabel('mqttLog', {})).toBe('Messages')
  })

  it('treats a demo MQTT message log like the live one', () => {
    expect(routeLabel('mqttServiceLog-demo', { service: 'MQTT World' })).toBe('MQTT World messages')
    expect(routeLabel('mqttLog-demo', {})).toBe('Messages')
  })

  it('names the request log of one LDAP service after the service', () => {
    expect(routeLabel('ldapServiceLog', { service: 'Directory' })).toBe('Directory requests')
  })

  it('names the request log of all LDAP services "Requests"', () => {
    expect(routeLabel('ldapLog', {})).toBe('Requests')
  })

  it('treats a demo LDAP request log like the live one', () => {
    expect(routeLabel('ldapServiceLog-demo', { service: 'Directory' })).toBe('Directory requests')
    expect(routeLabel('ldapLog-demo', {})).toBe('Requests')
  })

  it('names the mail log of one mail service after the service', () => {
    expect(routeLabel('mailServiceLog', { service: 'Mail Server' })).toBe('Mail Server mails')
  })

  it('names the mail log of all mail services "Mails"', () => {
    expect(routeLabel('mailLog', {})).toBe('Mails')
  })

  it('treats a demo mail log like the live one', () => {
    expect(routeLabel('mailServiceLog-demo', { service: 'Mail Server' })).toBe('Mail Server mails')
    expect(routeLabel('mailLog-demo', {})).toBe('Mails')
  })

  it('names the message log of one WebSocket service after the service', () => {
    expect(routeLabel('websocketServiceLog', { service: 'Chat' })).toBe('Chat messages')
  })

  it('names the message log of all WebSocket services "Messages"', () => {
    expect(routeLabel('websocketLog', {})).toBe('Messages')
  })

  it('treats a demo WebSocket message log like the live one', () => {
    expect(routeLabel('websocketServiceLog-demo', { service: 'Chat' })).toBe('Chat messages')
    expect(routeLabel('websocketLog-demo', {})).toBe('Messages')
  })

  it.each([
    ['httpService', { service: 'Books API' }, 'Books API'],
    ['kafkaService', { service: 'Orders' }, 'Orders'],
    ['kafkaTopic', { service: 'Orders', topic: 'mokapi.shop.products' }, 'mokapi.shop.products'],
    ['kafkaServer', { service: 'Orders', server: 'broker' }, 'broker'],
    ['kafkaGroup', { service: 'Orders', group: 'shop' }, 'shop'],
    ['kafkaGroupMember', { service: 'Orders', group: 'shop', member: 'm1' }, 'm1'],
    ['kafkaClient', { service: 'Orders', clientId: 'client-1' }, 'client-1'],
    ['mqttTopic', { service: 'Home', topic: 'home/livingroom/temperature' }, 'home/livingroom/temperature'],
    ['mqttClient', { service: 'Home', clientId: 'c1' }, 'c1'],
    ['websocketChannel', { service: 'Chat', channel: '/chat' }, '/chat'],
    ['websocketClient', { service: 'Chat', id: 'w1' }, 'w1'],
    ['smtpMailbox', { service: 'Mail', name: 'alice@foo.bar' }, 'alice@foo.bar'],
    ['ldapService', { service: 'Directory' }, 'Directory'],
  ])('shows the name in %s', (name, params, expected) => {
    expect(routeLabel(name, params)).toBe(expected)
  })

  it.each([
    ['dashboard', 'Overview'],
    ['serviceList', 'Services'],
    ['search', 'Search'],
    ['http', 'HTTP'],
    ['kafka', 'Kafka'],
    ['ldap', 'LDAP'],
    ['mail', 'Mail'],
    ['mqtt', 'MQTT'],
    ['websocket', 'Websocket'],
    ['jobs', 'Jobs'],
    ['job', 'Job'],
    ['configs', 'Configs'],
    ['config', 'Config'],
    ['faker', 'Faker'],
    ['playground', 'Playground'],
    ['timeline', 'Timeline'],
    ['httpRequest', 'HTTP Request'],
    ['kafkaMessage', 'Kafka Message'],
    ['smtpMail', 'Mail'],
    ['websocketEvent', 'Websocket Event'],
  ])('names the page %s "%s"', (name, expected) => {
    expect(routeLabel(name, { id: 'x' })).toBe(expected)
  })

  it('names a playground script after the script', () => {
    expect(routeLabel('playgroundScript', { name: 'orders.ts' })).toBe('orders.ts')
    expect(routeLabel('playgroundScript-demo', { name: 'orders.ts' })).toBe('orders.ts')
  })

  it('treats a demo route like the live route', () => {
    expect(routeLabel('kafkaTopic-demo', { topic: 'orders' })).toBe('orders')
    expect(routeLabel('faker-demo', {})).toBe('Faker')
    expect(routeLabel('job-demo', { id: 'x' })).toBe('Job')
  })

  it('returns undefined for a route it does not know', () => {
    expect(routeLabel('docs', {})).toBeUndefined()
    expect(routeLabel(undefined, {})).toBeUndefined()
  })
})

describe('routeMethod', () => {
  it('is the method of an HTTP webhook', () => {
    expect(routeMethod('httpWebhook', { service: 'Swagger Petstore', webhook: 'newPet', method: 'post' })).toBe('post')
  })

  it('treats a demo webhook like the live one', () => {
    expect(routeMethod('httpWebhook-demo', { service: 'Swagger Petstore', webhook: 'newPet', method: 'delete' })).toBe('delete')
  })

  it('is the method at the end of an HTTP endpoint path', () => {
    expect(routeMethod('httpEndpoint', { service: 'Swagger Petstore', endpoint: ['pet', '{petId}', 'get'] })).toBe('get')
    expect(routeMethod('httpEndpoint-demo', { service: 'Swagger Petstore', endpoint: ['pet', 'put'] })).toBe('put')
  })

  it('is undefined for an HTTP endpoint without a method', () => {
    expect(routeMethod('httpEndpoint', { service: 'Swagger Petstore', endpoint: ['pet', '{petId}'] })).toBeUndefined()
  })

  it('is undefined for pages that are no operation', () => {
    expect(routeMethod('kafkaTopic', { topic: 'orders' })).toBeUndefined()
    expect(routeMethod('httpService', { service: 'Swagger Petstore', method: 'post' })).toBeUndefined()
  })

  it('is undefined for a route without a name', () => {
    expect(routeMethod(undefined, {})).toBeUndefined()
    expect(routeMethod(Symbol('route'), {})).toBeUndefined()
  })
})

describe('routeLabel of the System view', () => {
  it('names the overview "System" and the startup values "System: Startup"', () => {
    expect(routeLabel('system', {})).toBe('System')
    expect(routeLabel('systemStartup', {})).toBe('System: Startup')
  })

  it('names an API after its name and the stores without an API after what they hold', () => {
    expect(routeLabel('systemStores', { store: ['kafka', 'Orders'] })).toBe('System: Orders')
    expect(routeLabel('systemStores', { store: ['default'] })).toBe('System: Default size')
    expect(routeLabel('systemStores', { store: ['http-client'] })).toBe('System: Outgoing HTTP requests')
  })

  it('names an address that shows no store "System"', () => {
    expect(routeLabel('systemStores', { store: ['unknown'] })).toBe('System')
  })

  it('treats the demo routes like the live ones', () => {
    expect(routeLabel('systemStartup-demo', {})).toBe('System: Startup')
    expect(routeLabel('systemStores-demo', { store: ['http', 'Swagger Petstore'] })).toBe('System: Swagger Petstore')
  })

  it('has no method', () => {
    expect(routeMethod('systemStores', { store: ['http', 'Orders'] })).toBeUndefined()
  })
})
