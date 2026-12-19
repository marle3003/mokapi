import { readonly, ref, type Ref } from 'vue'
import { saveToStorage } from './local-storage'

type Theme = 'dark' | 'light'

// Created on the first use instead of at import: the website is prerendered, and the document
// only exists in the browser.
let theme: Ref<Theme> | undefined

// The inline script in index.html sets the theme before the app starts, the app reads it from there.
// The server renders nothing that depends on it (the theme icon is picked by CSS).
function currentTheme(): Ref<Theme> {
  if (!theme) {
    const isLight = !import.meta.env.SSR && document.documentElement.getAttribute('data-theme') === 'light'
    theme = ref<Theme>(isLight ? 'light' : 'dark')
  }
  return theme
}

// Sets the same attributes as the inline script in index.html, keep both in sync.
function toggleTheme() {
  const next: Theme = currentTheme().value === 'dark' ? 'light' : 'dark'
  currentTheme().value = next
  const root = document.documentElement
  root.setAttribute('data-theme', next)
  root.setAttribute('style', 'color-scheme:' + next)
  root.setAttribute('data-bs-theme', next)
  saveToStorage('theme', next)
}

export function useTheme() {
  return { theme: readonly(currentTheme()), toggleTheme }
}
