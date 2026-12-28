import { onUnmounted, ref } from 'vue'

export type CopyResult = 'copied' | 'selected'

// What a copy button says after the click, and what a screen reader hears
export const copyLabels: Record<CopyResult, string> = { copied: 'Copied', selected: 'Press Ctrl+C' }
export const copyAnnouncements: Record<CopyResult, string> = {
  copied: 'Copied to the clipboard',
  selected: 'Selected. Press Ctrl+C, or Cmd+C on a Mac, to copy.',
}

// Copy for a button beside a text: `copied` is what happened, `copy` is the click. A page that is not https or localhost (a pod)
// has no clipboard, and the browser can refuse it as well. The text is selected then, for the user to copy it. `shown` is the element
// that holds the text.
export function useCopyText(text: () => string, shown: () => HTMLElement | null | undefined) {
  const copied = ref<CopyResult>()
  let reset: ReturnType<typeof setTimeout> | undefined

  function select() {
    const element = shown()
    const selection = window.getSelection()
    if (element && selection) {
      selection.selectAllChildren(element)
    }
  }

  async function copy() {
    clearTimeout(reset)
    try {
      await navigator.clipboard.writeText(text())
      copied.value = 'copied'
      reset = setTimeout(() => { copied.value = undefined }, 2000)
    } catch {
      select()
      copied.value = 'selected'
    }
  }

  onUnmounted(() => clearTimeout(reset))
  return { copied, copy }
}
