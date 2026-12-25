// The keys of a list of entries (paths, topics, ...): up and down move the focus, Enter opens the
// entry that has it.
export type ListKeyAction = 'previous' | 'next' | 'open'

const keyActions: Record<string, ListKeyAction> = {
  ArrowUp: 'previous',
  ArrowDown: 'next',
  Enter: 'open',
}

// A key with a modifier (Ctrl+Enter opens a new tab), while composing text, or already handled by
// something else is not ours.
export function listKeyAction(event: KeyboardEvent): ListKeyAction | undefined {
  if (event.defaultPrevented || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
    return undefined
  }
  return keyActions[event.key]
}

// The entry that gets the focus. It stops at both ends and starts at the first entry when none has the
// focus (`current` is -1). Without entries there is none (-1).
export function stepIndex(count: number, current: number, action: 'previous' | 'next'): number {
  if (count === 0) {
    return -1
  }
  if (current < 0) {
    return 0
  }
  return Math.min(Math.max(current + (action === 'next' ? 1 : -1), 0), count - 1)
}
