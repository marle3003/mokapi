import { describe, expect, it } from 'vitest'
import { match, type Query } from '../../lib/events'

const incoming = { id: '1', traits: { namespace: 'http', name: 'Petstore', path: '/pet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: '/pet' }, response: { statusCode: 200 } } }
const webhook = { id: '2', traits: { namespace: 'http', name: 'Petstore', webhook: 'newPet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: 'http://receiver/pets' }, response: { statusCode: 200 } } }
const unreachable = { id: '3', traits: { namespace: 'http', name: 'Petstore', webhook: 'newPet', method: 'POST' }, time: '', data: { request: { method: 'POST', url: 'http://receiver/pets' }, error: 'connection refused' } }

const query = (http: Query['http']): Query => ({ labels: [], http })

describe('match', () => {
  describe('webhook filter', () => {
    it('leaves out webhook calls when webhook is false', () => {
      expect(match(webhook, query({ webhook: false }))).toBe(false)
      expect(match(unreachable, query({ webhook: false }))).toBe(false)
    })

    it('keeps incoming requests when webhook is false', () => {
      expect(match(incoming, query({ webhook: false }))).toBe(true)
    })

    it('keeps only webhook calls when webhook is true', () => {
      expect(match(webhook, query({ webhook: true }))).toBe(true)
      expect(match(unreachable, query({ webhook: true }))).toBe(true)
      expect(match(incoming, query({ webhook: true }))).toBe(false)
    })

    it('keeps webhook calls without the filter', () => {
      expect(match(webhook, query({ methods: ['POST'] }))).toBe(true)
      expect(match(webhook, { labels: [{ name: 'webhook', value: 'newPet' }] })).toBe(true)
    })

    it('combines with other http filters', () => {
      expect(match(incoming, query({ webhook: false, statusCode: '200' }))).toBe(true)
      expect(match(incoming, query({ webhook: false, statusCode: '404' }))).toBe(false)
    })
  })

  describe('webhook call without response', () => {
    it('matches no status code', () => {
      expect(match(unreachable, query({ statusCode: '200' }))).toBe(false)
      expect(match(unreachable, query({ statusCode: '5xx' }))).toBe(false)
    })

    it('matches no response header', () => {
      expect(match(unreachable, query({ responseHeaders: [{ name: 'Content-Type', value: '' }] }))).toBe(false)
    })
  })
})
