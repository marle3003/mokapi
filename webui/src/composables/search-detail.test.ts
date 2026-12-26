import { describe, expect, it } from 'vitest'
import { eventSubject, ldapEntryTitle, serviceOf } from './search-detail'
import type { SearchTarget } from './search-key'

describe('eventSubject', () => {
  it.each([
    ['http', 'request', 'HTTP request'],
    ['kafka', 'message', 'Kafka message'],
    ['kafka', 'request', 'Kafka request'],
    ['mqtt', 'message', 'MQTT message'],
    ['mqtt', 'request', 'MQTT request'],
    ['websocket', 'message', 'WebSocket message'],
    ['websocket', 'connection', 'WebSocket event'],
    ['ldap', 'search', 'LDAP request'],
    ['mail', undefined, 'Mail'],
    ['job', undefined, 'Job'],
  ])('names a %s event of the type %s like its panel does: %s', (namespace, type, subject) => {
    expect(eventSubject(namespace, type)).toBe(subject)
  })

  it('names a log entry of Mokapi or of a service by its type', () => {
    expect(eventSubject('', 'log')).toBe('Log entry')
    expect(eventSubject('http', 'log')).toBe('Log entry')
  })

  // a link to an event that the store no longer keeps has the key only, without the type of the event
  it('names an event of a known protocol without its type by the protocol', () => {
    expect(eventSubject('kafka', undefined)).toBe('Kafka event')
    expect(eventSubject('mqtt', undefined)).toBe('MQTT event')
    expect(eventSubject('websocket', undefined)).toBe('WebSocket event')
    expect(eventSubject('http', undefined)).toBe('HTTP request')
  })

  it('has a name for a namespace that the dashboard does not know', () => {
    expect(eventSubject('plugin', undefined)).toBe('Event')
    expect(eventSubject('', undefined)).toBe('Event')
  })
})

describe('ldapEntryTitle', () => {
  it('is the DN, the root entry has none', () => {
    expect(ldapEntryTitle('cn=alice,dc=mokapi,dc=io')).toBe('cn=alice,dc=mokapi,dc=io')
    expect(ldapEntryTitle('')).toBe('Root entry')
  })
})

describe('serviceOf', () => {
  const of = (target: SearchTarget) => serviceOf(target)

  it('is the service of a service, a path and an entry of a topic, a channel or a mailbox', () => {
    expect(of({ kind: 'service', protocol: 'kafka', service: 'Orders' })).toEqual({ type: 'kafka', name: 'Orders' })
    expect(of({ kind: 'path', service: 'Petstore', path: '/pet' })).toEqual({ type: 'http', name: 'Petstore' })
    expect(of({ kind: 'path', service: 'Petstore', path: '/pet', method: 'GET' })).toEqual({ type: 'http', name: 'Petstore' })
    expect(of({ kind: 'entry', protocol: 'mqtt', service: 'Home', name: 'sensors/a' })).toEqual({ type: 'mqtt', name: 'Home' })
    expect(of({ kind: 'entry', protocol: 'websocket', service: 'Chat', name: '/chat' })).toEqual({ type: 'websocket', name: 'Chat' })
    expect(of({ kind: 'entry', protocol: 'mail', service: 'Mail', name: 'alice@mokapi.io' })).toEqual({ type: 'mail', name: 'Mail' })
  })

  // the entry of a directory is read on its own, the service is not needed to show it
  it('is none for an LDAP entry, an event and a file, which load themselves', () => {
    expect(of({ kind: 'entry', protocol: 'ldap', service: 'HR', name: 'cn=alice' })).toBeUndefined()
    expect(of({ kind: 'event', namespace: 'http', id: 'e1' })).toBeUndefined()
    expect(of({ kind: 'config', id: 'c1' })).toBeUndefined()
    expect(serviceOf(undefined)).toBeUndefined()
  })

  it('is the service of an LDAP directory itself', () => {
    expect(of({ kind: 'service', protocol: 'ldap', service: 'HR' })).toEqual({ type: 'ldap', name: 'HR' })
  })
})
