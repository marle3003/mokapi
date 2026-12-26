import { describe, expect, it } from 'vitest'
import { endpointMethod, logTabOfEntry, sidesOf, type SidesRoute } from './service-sides'

function route(name: string, params: SidesRoute['params'], hash = '', query: SidesRoute['query'] = {}): SidesRoute {
  return { name, params, hash, query }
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
    ])('%s has the service and no entry', (name, type) => {
      expect(sidesOf(route(name, { service: 'Shop' }))).toEqual({ type, service: 'Shop', tab: undefined, entry: undefined })
      expect(sidesOf(route(`${name}-demo`, { service: 'Shop' }))?.type).toBe(type)
    })

    it('has the log as the tab of LDAP, which starts with it: the address without a hash shows its requests', () => {
      expect(sidesOf(route('ldapService', { service: 'Shop' }))).toEqual({ type: 'ldap', service: 'Shop', tab: 'requests', logTab: 'requests', entry: undefined })
      expect(sidesOf(route('ldapService-demo', { service: 'Shop' }))?.type).toBe('ldap')
      expect(sidesOf(route('ldapService', { service: 'Shop' }, '#L3'))?.logTab).toBe('requests')
    })

    it('takes the selected request of LDAP from the address without a hash', () => {
      expect(sidesOf(route('ldapService', { service: 'Shop' }, '', { request: 'r1' }))?.selection).toEqual({ key: 'request', id: 'r1' })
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

describe('sidesOf: the selected row of a log', () => {
  const logOf = (r: SidesRoute) => {
    const sides = sidesOf(r)
    return { logTab: sides?.logTab, selection: sides?.selection, tab: sides?.tab }
  }

  describe('entry with a selection in its query', () => {
    it.each([
      ['httpEndpoint', { service: 'S', endpoint: ['pet'] }, { request: 'r1' }, 'requests', 'request'],
      ['httpWebhook', { service: 'S', webhook: 'newPet', method: 'post' }, { request: 'r1' }, 'webhooks', 'request'],
      ['kafkaTopic', { service: 'S', topic: 'orders' }, { message: 'r1' }, 'messages', 'message'],
      ['mqttTopic', { service: 'S', topic: 'orders' }, { message: 'r1' }, 'messages', 'message'],
      ['websocketChannel', { service: 'S', channel: 'chat' }, { message: 'r1' }, 'messages', 'message'],
    ])('%s shows its log tab with the row', (name, params, query, logTab, key) => {
      expect(logOf(route(name, params, '', query)).logTab).toBe(logTab)
      expect(sidesOf(route(name, params, '', query))?.selection).toEqual({ key, id: 'r1' })
      expect(sidesOf(route(`${name}-demo`, params, '', query))?.logTab).toBe(logTab)
    })

    it('keeps the tab of the entry for the callers that read it', () => {
      expect(logOf(route('httpEndpoint', { service: 'S', endpoint: ['pet'] }, '', { request: 'r1' })).tab).toBe('paths')
    })

    it('shows no log without a selection', () => {
      expect(logOf(route('httpEndpoint', { service: 'S', endpoint: ['pet'] }))).toEqual({ logTab: undefined, selection: undefined, tab: 'paths' })
    })

    it('ignores the selection of another log or an empty one', () => {
      expect(logOf(route('kafkaTopic', { service: 'S', topic: 't' }, '', { request: 'r1' })).logTab).toBeUndefined()
      expect(logOf(route('httpEndpoint', { service: 'S', endpoint: ['pet'] }, '', { request: '' })).logTab).toBeUndefined()
    })

    it('has no log for a mailbox, its mails open as full view', () => {
      expect(logOf(route('smtpMailbox', { service: 'S', name: 'a@b.c' }, '', { message: 'm1' })).logTab).toBeUndefined()
    })
  })

  describe('log tab of a service', () => {
    it.each([
      ['httpService', '#tab-requests', 'request'],
      ['httpService', '#tab-webhooks', 'request'],
      ['httpService', '#tab-streaming', 'request'],
      ['kafkaService', '#tab-messages', 'message'],
      ['mqttService', '#tab-messages', 'message'],
      ['websocketService', '#tab-messages', 'message'],
      ['mailService', '#tab-mails', 'message'],
      ['ldapService', '#tab-requests', 'request'],
    ])('%s %s is the active log, with and without a row', (name, hash, key) => {
      const tab = hash.slice('#tab-'.length)
      expect(logOf(route(name, { service: 'S' }, hash))).toEqual({ logTab: tab, selection: undefined, tab })
      expect(sidesOf(route(name, { service: 'S' }, hash, { [key]: 'r1' }))?.selection).toEqual({ key, id: 'r1' })
      expect(sidesOf(route(`${name}-demo`, { service: 'S' }, hash, { [key]: 'r1' }))?.logTab).toBe(tab)
    })

    it('stays on the tab Webhooks for a call of all webhooks', () => {
      expect(logOf(route('httpService', { service: 'S' }, '#tab-webhooks', { request: 'r1' }))).toEqual({
        logTab: 'webhooks', selection: { key: 'request', id: 'r1' }, tab: 'webhooks',
      })
    })

    it.each(['#tab-paths', '#tab-servers', '#tab-configs', ''])('ignores a selection on the tab "%s", which has no log', (hash) => {
      expect(logOf(route('httpService', { service: 'S' }, hash, { request: 'r1' })).logTab).toBeUndefined()
      expect(sidesOf(route('httpService', { service: 'S' }, hash, { request: 'r1' }))?.selection).toBeUndefined()
    })

    it('ignores the key of another log', () => {
      expect(sidesOf(route('kafkaService', { service: 'S' }, '#tab-messages', { request: 'r1' }))?.selection).toBeUndefined()
    })

    it('works for a route without a query', () => {
      expect(sidesOf({ name: 'httpService', params: { service: 'S' }, hash: '#tab-requests' })?.logTab).toBe('requests')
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

describe('logTabOfEntry', () => {
  it.each([
    ['httpEndpoint', { service: 'S', endpoint: ['pet'] }, 'requests'],
    ['httpWebhook', { service: 'S', webhook: 'newPet', method: 'post' }, 'webhooks'],
    ['kafkaTopic', { service: 'S', topic: 'orders' }, 'messages'],
    ['mqttTopic', { service: 'S', topic: 'orders' }, 'messages'],
    ['websocketChannel', { service: 'S', channel: 'chat' }, 'messages'],
    ['httpEndpoint-demo', { service: 'S', endpoint: ['pet'] }, 'requests'],
  ])('%s shows its log in the tab %s, with or without a selected row', (name, params, tab) => {
    expect(logTabOfEntry(route(name, params))).toBe(tab)
  })

  it('is none for a mailbox, whose mails open as full view, and for the routes of a service', () => {
    expect(logTabOfEntry(route('smtpMailbox', { service: 'S', name: 'a@b.c' }))).toBeUndefined()
    expect(logTabOfEntry(route('httpService', { service: 'S' }, '#tab-requests'))).toBeUndefined()
  })
})
