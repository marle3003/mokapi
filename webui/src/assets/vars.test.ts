import fs from 'node:fs'
import path from 'node:path'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'

// read from disk: Vitest replaces imported CSS by an empty string, also with ?raw
const css = fs.readFileSync(path.resolve(__dirname, 'vars.css'), 'utf8')

// An undefined variable makes `border-color: var(...)` fall back to the text color.
describe('dashboard nav border variables', () => {
  beforeAll(() => {
    const style = document.createElement('style')
    style.textContent = css
    document.head.appendChild(style)
  })

  afterEach(() => document.documentElement.removeAttribute('data-theme'))

  function valueIn(theme: 'dark' | 'light', variable: string) {
    document.documentElement.setAttribute('data-theme', theme)
    const style = getComputedStyle(document.documentElement)
    const value = style.getPropertyValue(variable).trim()
    // follow a reference to another variable, so that a misspelled one counts as no value
    const reference = value.match(/^var\((--[\w-]+)\)$/)?.[1]
    return reference ? style.getPropertyValue(reference).trim() : value
  }

  it.each(['--dashboard-nav-border', '--dashboard-nav-border-active'])('%s has its own value in the dark theme', variable => {
    const dark = valueIn('dark', variable)

    expect(dark).not.toBe('')
    expect(dark).not.toBe(valueIn('light', variable))
    expect(dark).not.toBe(valueIn('dark', '--color-text'))
  })
})
