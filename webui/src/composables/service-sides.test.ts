import { describe, expect, it } from 'vitest'
import { endpointMethod, sidesOf, type SidesRoute } from './service-sides'

function route(name: string, params: SidesRoute['params'], hash = ''): SidesRoute {
  return { name, params, hash }
}

describe('sidesOf', () => {
  describe('entry routes', () => {
    it.each([
      ['httpEndpoint', 'http', { service: 'Petstore', endpoint: ['pet', '{petId}'] }, 'paths', 'pet/{petId}'],
      ['httpWebhook', 'http', { service: 'Petstore', webhook: 'newPet', method: 'post' }, 'webhooks', 'newPet'],
      ['kafkaTopic', 'kafka', { service: 'Orders', topic: 'orders.created' }, 'topics', 'orders.created'],
      ['mqttTopic', 'mqtt', { service: 'Sensors', topic: 'sensors/temp' }, 'topics', 'sensors/temp'],
      ['websocketChannel', 'websocket', { service: 'Chat', channel: '/chats/{roomId}' }, 'channels', '/chats/{roomId}'],
      ['smtpMailbox', 'mail', { service: 'Mail', name: 'alice@example.com' }, 'mailboxes', 'alice@example.com'],
    ])('%s is an entry of the list of its service', (name, type, params, tab, entry) => {
      expect(sidesOf(route(name, params))).toEqual({ type, service: params.service, tab, entry })
    })

    it('knows the routes of the demo dashboard', () => {
      expect(sidesOf(route('kafkaTopic-demo', { service: 'Orders', topic: 'orders' })))
        .toEqual({ type: 'kafka', service: 'Orders', tab: 'topics', entry: 'orders' })
      expect(sidesOf(route('httpEndpoint-demo', { service: 'Petstore', endpoint: ['pet'] }))?.entry).toBe('pet')
    })

    it('takes the tab from the route and not from the hash, which belongs to the sub tabs of the entry', () => {
      expect(sidesOf(route('kafkaTopic', { service: 'Orders', topic: 'orders' }, '#tab-partitions'))?.tab).toBe('topics')
    })

    it('keeps a name with a slash as it is', () => {
      expect(sidesOf(route('kafkaTopic', { service: 'Orders', topic: 'a/b' }))?.entry).toBe('a/b')
    })

    describe('HTTP path and method', () => {
      const entry = (endpoint: string[] | string | undefined) => sidesOf(route('httpEndpoint', { service: 'Petstore', endpoint: endpoint as string[] }))?.entry

      it('is the path for the URL of the path and of each of its methods', () => {
        expect(entry(['pet'])).toBe('pet')
        expect(entry(['pet', 'post'])).toBe('pet')
        expect(entry(['pet', '{petId}', 'delete'])).toBe('pet/{petId}')
      })

      it('removes only the last segment, a path with a method name inside stays', () => {
        expect(entry(['pet', 'post', 'get'])).toBe('pet/post')
      })

      it('keeps a single segment that is a method name, it can only be a path', () => {
        expect(entry(['get'])).toBe('get')
      })

      it('reads a single segment given as string', () => {
        expect(entry('pet')).toBe('pet')
      })

      it('has no entry for the URL without a path', () => {
        expect(entry(undefined)).toBeUndefined()
        expect(entry([])).toBeUndefined()
      })
    })
  })

  describe('service routes', () => {
    it.each([
      ['httpService', 'http'],
      ['kafkaService', 'kafka'],
      ['mqttService', 'mqtt'],
      ['websocketService', 'websocket'],
      ['mailService', 'mail'],
      ['ldapService', 'ldap'],
    ])('%s has the service and no entry', (name, type) => {
      expect(sidesOf(route(name, { service: 'Shop' }))).toEqual({ type, service: 'Shop', tab: undefined, entry: undefined })
      expect(sidesOf(route(`${name}-demo`, { service: 'Shop' }))?.type).toBe(type)
    })

    it('takes the tab from the hash', () => {
      expect(sidesOf(route('httpService', { service: 'Shop' }, '#tab-servers'))?.tab).toBe('servers')
    })

    it.each(['#L3', '#tab-', '#servers'])('has no tab for the hash "%s"', (hash) => {
      expect(sidesOf(route('httpService', { service: 'Shop' }, hash))?.tab).toBeUndefined()
    })
  })

  describe('other routes', () => {
    it.each([
      'dashboard', 'http', 'httpServiceLog', 'httpServiceStreams', 'httpRequest', 'kafkaServiceLog', 'kafkaGroup', 'kafkaGroupMember',
      'kafkaClient', 'kafkaServer', 'kafkaMessage', 'kafkaRequest', 'mqttClient', 'websocketClient', 'smtpMail', 'ldapServiceLog',
      'httpEndpointLegacy', 'jobs', 'configs',
    ])('%s has no sides', (name) => {
      expect(sidesOf(route(name, { service: 'Shop' }))).toBeUndefined()
      expect(sidesOf(route(`${name}-demo`, { service: 'Shop' }))).toBeUndefined()
    })

    it('has no sides without a name or a service', () => {
      expect(sidesOf({ name: undefined, params: {}, hash: '' })).toBeUndefined()
      expect(sidesOf(route('httpService', {}))).toBeUndefined()
    })
  })
})

describe('endpointMethod', () => {
  it('is the last segment if it is a method', () => {
    expect(endpointMethod(['pet', '{petId}', 'get'])).toBe('get')
  })

  it('is none if the last segment is not a method', () => {
    expect(endpointMethod(['pet', '{petId}'])).toBeUndefined()
  })

  it('is none for a single segment or without segments, they can only be a path', () => {
    expect(endpointMethod(['get'])).toBeUndefined()
    expect(endpointMethod(undefined)).toBeUndefined()
  })

  it('knows every method of the dashboard', () => {
    for (const method of ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query']) {
      expect(endpointMethod(['pet', method])).toBe(method)
    }
  })
})
