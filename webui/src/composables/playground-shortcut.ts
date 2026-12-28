// Ctrl/Cmd+Enter runs the script. Monaco binds it to "insert line below", so the editor registers its own action
// (ScriptEditor.vue). This is the same key for everything outside of the editor and the label of the Run button.

// Both modifiers on every system, like the shortcuts of Monaco's CtrlCmd
export function isRunShortcut(e: KeyboardEvent): boolean {
  return e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey
}

export function runShortcutLabel(): string {
  return `${/Mac|iPhone|iPad/.test(navigator.platform) ? '⌘' : 'Ctrl'} Enter`
}
