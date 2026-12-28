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

// White text sits on every badge, so each badge color needs the WCAG contrast of normal text.
describe('badge colors', () => {
  const assets = (file: string) => fs.readFileSync(path.resolve(__dirname, file), 'utf8')
  const methods = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query']
  const statusClasses = ['success', 'redirect', 'client-error', 'server-error']

  beforeAll(() => {
    const style = document.createElement('style')
    style.textContent = css
    document.head.appendChild(style)
  })

  afterEach(() => document.documentElement.removeAttribute('data-theme'))

  const badgeVariables = [...css.matchAll(/(--badge-bg-[\w-]+):/g)].map(m => m[1]!)

  function luminance(hex: string) {
    const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
      .map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)))
    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
  }
  const contrastToWhite = (hex: string) => 1.05 / (luminance(hex) + 0.05)

  // the background-color of a rule whose selector list contains `selector`
  function backgroundOf(file: string, selector: string) {
    for (const [, selectors, body] of assets(file).matchAll(/([^{}]+)\{([^}]*)\}/g)) {
      if (selectors!.split(',').map(s => s.trim()).includes(selector)) {
        return body!.match(/background-color:\s*([^;]+);/)?.[1]?.trim()
      }
    }
  }

  it('are defined', () => {
    expect(badgeVariables.length).toBeGreaterThan(0)
  })

  it.each(['dark', 'light'] as const)('%s theme: every badge color has at least 4.5:1 against white', theme => {
    document.documentElement.setAttribute('data-theme', theme)
    const style = getComputedStyle(document.documentElement)

    for (const variable of badgeVariables) {
      const value = style.getPropertyValue(variable).trim()
      expect(value, variable).toMatch(/^#[0-9a-f]{6}$/i)
      expect(contrastToWhite(value), `${variable} ${value}`).toBeGreaterThanOrEqual(4.5)
    }
  })

  it.each(methods)('HTTP method %s has a badge color', method => {
    expect(badgeVariables).toContain(backgroundOf('http.css', `.operation.${method}`)?.match(/^var\((.+)\)$/)?.[1])
  })

  it.each(statusClasses)('HTTP status class %s has a badge color', statusClass => {
    expect(badgeVariables).toContain(backgroundOf('http.css', `.status-code.${statusClass}`)?.match(/^var\((.+)\)$/)?.[1])
  })

  it.each(['http.css', 'mqtt.css', 'ldap.css'])('%s sets badge backgrounds only from badge colors', file => {
    const backgrounds = [...assets(file).matchAll(/([^{}]+)\{([^}]*)\}/g)]
      .filter(([, selectors]) => /\.(operation|status-code)\./.test(selectors!) && !selectors!.includes('.active'))
      .map(([, , body]) => body!.match(/background-color:\s*([^;]+);/)?.[1]?.trim())
      .filter(Boolean)

    expect(backgrounds.length).toBeGreaterThan(0)
    for (const background of backgrounds) {
      expect(background).toMatch(/^var\(--badge-bg-[\w-]+\)$/)
    }
  })
})

// The content of a service view lies on the plain background (no card), so the muted text of its
// table headers and zeros has to be readable on it.
describe('flat content surface', () => {
  beforeAll(() => {
    const style = document.createElement('style')
    style.textContent = css
    document.head.appendChild(style)
  })

  afterEach(() => document.documentElement.removeAttribute('data-theme'))

  function valueIn(theme: 'dark' | 'light', variable: string): string {
    document.documentElement.setAttribute('data-theme', theme)
    const style = getComputedStyle(document.documentElement)
    const value = style.getPropertyValue(variable).trim()
    const reference = value.match(/^var\((--[\w-]+)\)$/)?.[1]
    return reference ? style.getPropertyValue(reference).trim() : value
  }

  function rgb(color: string): number[] {
    if (color.startsWith('#')) {
      const hex = color.length === 4 ? [...color.slice(1)].map(c => c + c).join('') : color.slice(1)
      return [0, 2, 4].map(i => parseInt(hex.slice(i, i + 2), 16))
    }
    return color.match(/\d+/g)!.slice(0, 3).map(Number)
  }

  function contrast(foreground: string, background: string) {
    const luminance = (color: string) => {
      const [r, g, b] = rgb(color).map(v => v / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)))
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
    }
    const [lighter, darker] = [luminance(foreground), luminance(background)].sort((a, b) => b - a)
    return (lighter! + 0.05) / (darker! + 0.05)
  }

  it.each(['--layout-content-background', '--layout-table-hover-background'])('%s has a value in both themes', variable => {
    expect(valueIn('dark', variable)).not.toBe('')
    expect(valueIn('light', variable)).not.toBe('')
  })

  it('is white in the light theme and the page background in the dark theme', () => {
    expect(valueIn('light', '--layout-content-background')).toBe('#fff')
    expect(valueIn('dark', '--layout-content-background')).toBe(valueIn('dark', '--color-background'))
  })

  it('shows a hovered row apart from the content', () => {
    for (const theme of ['dark', 'light'] as const) {
      expect(valueIn(theme, '--layout-table-hover-background'), theme).not.toBe(valueIn(theme, '--layout-content-background'))
    }
  })

  it.each(['dark', 'light'] as const)('%s theme: muted and subtle text have at least 4.5:1 on the content', theme => {
    const background = valueIn(theme, '--layout-content-background')

    for (const variable of ['--layout-text', '--layout-text-muted', '--layout-text-subtle']) {
      expect(contrast(valueIn(theme, variable), background), variable).toBeGreaterThanOrEqual(4.5)
    }
  })
})

// The parts of the memory bar in the System view. Their legend has every number as text, so the colors don't carry it alone, but
// each part still stands out from the content (3:1 for a graphic).
describe('memory bar colors', () => {
  const variables = ['--layout-memory-events', '--layout-memory-rest', '--layout-memory-outside']

  beforeAll(() => {
    const style = document.createElement('style')
    style.textContent = css
    document.head.appendChild(style)
  })

  afterEach(() => document.documentElement.removeAttribute('data-theme'))

  function valueIn(theme: 'dark' | 'light', variable: string): string {
    document.documentElement.setAttribute('data-theme', theme)
    const style = getComputedStyle(document.documentElement)
    const value = style.getPropertyValue(variable).trim()
    const reference = value.match(/^var\((--[\w-]+)\)$/)?.[1]
    return reference ? style.getPropertyValue(reference).trim() : value
  }

  function luminance(color: string) {
    // #fff is white
    const hex = color.length === 4 ? `#${[...color.slice(1)].map(c => c + c).join('')}` : color
    const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
      .map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)))
    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
  }

  function contrast(a: string, b: string) {
    const [lighter, darker] = [luminance(a), luminance(b)].sort((x, y) => y - x)
    return (lighter! + 0.05) / (darker! + 0.05)
  }

  it.each(['dark', 'light'] as const)('%s theme: has a value for each part, and a different one for each', theme => {
    const values = variables.map(variable => valueIn(theme, variable))

    expect(values.every(value => /^#[0-9a-f]{6}$/i.test(value))).toBe(true)
    expect(new Set(values).size).toBe(values.length)
  })

  it.each(['dark', 'light'] as const)('%s theme: each part has at least 3:1 against the content', theme => {
    const background = valueIn(theme, '--layout-content-background')

    for (const variable of variables) {
      expect(contrast(valueIn(theme, variable), background), variable).toBeGreaterThanOrEqual(3)
    }
  })
})
