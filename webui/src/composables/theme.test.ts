import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

type UseTheme = typeof import('./theme').useTheme

const html = document.documentElement

// The theme is shared state of the module, so every test gets a fresh one.
async function loadTheme(): Promise<ReturnType<UseTheme>> {
  vi.resetModules()
  const { useTheme } = await import('./theme')
  return useTheme()
}

describe('theme', () => {
  beforeEach(() => {
    html.setAttribute('data-theme', 'dark')
    html.removeAttribute('data-bs-theme')
    html.removeAttribute('style')
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('reads the theme the page was loaded with', async () => {
    html.setAttribute('data-theme', 'light')

    const { theme } = await loadTheme()

    expect(theme.value).toBe('light')
  })

  it('does not touch the document when the module is imported', async () => {
    const getAttribute = vi.spyOn(html, 'getAttribute')
    const setAttribute = vi.spyOn(html, 'setAttribute')
    vi.resetModules()

    await import('./theme')

    expect(getAttribute).not.toHaveBeenCalled()
    expect(setAttribute).not.toHaveBeenCalled()
  })

  describe('toggleTheme', () => {
    it('switches from dark to light and back', async () => {
      const { theme, toggleTheme } = await loadTheme()

      toggleTheme()
      expect(theme.value).toBe('light')

      toggleTheme()
      expect(theme.value).toBe('dark')
    })

    it('sets the attributes the page script sets on load', async () => {
      const { toggleTheme } = await loadTheme()

      toggleTheme()

      expect(html.getAttribute('data-theme')).toBe('light')
      expect(html.getAttribute('data-bs-theme')).toBe('light')
      expect(html.getAttribute('style')).toBe('color-scheme:light')
    })

    it('stores the theme as a plain string', async () => {
      const { toggleTheme } = await loadTheme()

      toggleTheme()

      expect(localStorage.getItem('theme')).toBe('light')
    })

    it('switches although saving fails', async () => {
      const { theme, toggleTheme } = await loadTheme()
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError')
      })

      expect(() => toggleTheme()).not.toThrow()

      expect(theme.value).toBe('light')
      expect(html.getAttribute('data-theme')).toBe('light')
    })
  })

  it('shares the theme between callers', async () => {
    const first = await loadTheme()
    const { useTheme } = await import('./theme')

    first.toggleTheme()

    expect(useTheme().theme.value).toBe('light')
  })
})
