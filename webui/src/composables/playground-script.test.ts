import { describe, expect, it } from 'vitest'
import { formatScriptName, isPlaygroundScript } from './playground-script'

describe('isPlaygroundScript', () => {
  it('is true for the URL of a playground script, as Mokapi reports it and as it is shown', () => {
    expect(isPlaygroundScript('playground:///orders.ts')).toBe(true)
    expect(isPlaygroundScript('playground:/orders.ts')).toBe(true)
  })

  it('is false for other files, URLs and a missing value', () => {
    expect(isPlaygroundScript('examples/mokapi/orders.ts')).toBe(false)
    expect(isPlaygroundScript('file://cron.js')).toBe(false)
    expect(isPlaygroundScript('my-playground:/orders.ts')).toBe(false)
    expect(isPlaygroundScript('')).toBe(false)
    expect(isPlaygroundScript(undefined)).toBe(false)
  })
})

describe('formatScriptName', () => {
  it('drops the empty host of a playground script URL', () => {
    expect(formatScriptName('playground:///orders.ts')).toBe('playground:/orders.ts')
  })

  it('keeps a name that is already formatted', () => {
    expect(formatScriptName('playground:/orders.ts')).toBe('playground:/orders.ts')
  })

  it('leaves every other name as it is', () => {
    expect(formatScriptName('file://cron.js')).toBe('file://cron.js')
    expect(formatScriptName('examples/mokapi/pets.js')).toBe('examples/mokapi/pets.js')
  })
})
