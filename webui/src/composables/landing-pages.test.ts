import { describe, expect, it } from 'vitest'
import { landingPages } from './landing-pages'
import { maxDescriptionLength, minDescriptionLength } from './description-length'

describe('landing pages', () => {
  it('has the six protocols', () => {
    expect(Object.keys(landingPages)).toEqual(['http', 'kafka', 'ldap', 'mail', 'mqtt', 'websocket'])
  })

  it.each(Object.entries(landingPages))('%s has its path, a card title and a description', (tech, page) => {
    expect(page.path).toBe(`/${tech}`)
    expect(page.cardTitle).not.toBe('')
    expect(page.description.length).toBeGreaterThanOrEqual(minDescriptionLength)
    expect(page.description.length).toBeLessThanOrEqual(maxDescriptionLength)
  })
})
