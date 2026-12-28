<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import type * as Monaco from 'monaco-editor/editor/editor.api.js'
import { useTheme } from '@/composables/theme'
import type { ErrorMarker } from '@/composables/playground-output'

const source = defineModel<string>({ required: true })
const props = defineProps<{
  fileName: string
  markers?: ErrorMarker[]
}>()
// Ctrl/Cmd+Enter in the editor
const emit = defineEmits<{ run: [] }>()

const { theme } = useTheme()
const container = shallowRef<HTMLElement>()
// Monaco and what the editor keeps per script come from a chunk of their own (see playground-monaco.ts)
let session: typeof import('@/composables/playground-monaco') | undefined
let monaco: typeof Monaco | undefined
let editor: Monaco.editor.IStandaloneCodeEditor | undefined
let model: Monaco.editor.ITextModel | undefined
// The marked line as Monaco keeps it: it moves with the text, so "Go to line" finds the line after text above it was added.
let markedLines: Monaco.editor.IEditorDecorationsCollection | undefined

// Monaco loads in a chunk of its own: a request to go to the line that comes before it is ready is done when it is.
let goToErrorWhenReady = false

const themeOf = () => (theme.value === 'light' ? 'vs' : 'vs-dark')

function showMarkers() {
  if (!monaco || !model) return
  const markers = props.markers ?? []
  monaco.editor.setModelMarkers(model, 'mokapi', markers.map((m) => ({
    severity: monaco!.MarkerSeverity.Error,
    message: m.message,
    startLineNumber: m.line,
    startColumn: m.column ?? 1,
    endLineNumber: m.line,
    endColumn: m.column ? m.column + 1 : model!.getLineMaxColumn(m.line)
  })))
  markedLines?.set(markers.map((m) => ({
    range: new monaco!.Range(m.line, 1, m.line, 1),
    options: { description: 'mokapi-error-line', stickiness: monaco!.editor.TrackedRangeStickiness.NeverGrowsWhenTypingAtEdges }
  })))
}

// A change that doesn't come from the user (Discard changes) is an edit of the editor, so Undo brings the text back.
function replaceContent(value: string) {
  model?.pushEditOperations([], [{ range: model.getFullModelRange(), text: value }], () => null)
}

onMounted(async () => {
  if (import.meta.env.SSR) return
  session = await import('@/composables/playground-monaco')
  monaco = await session.loadMonaco()
  if (!container.value) return // unmounted while Monaco was loading

  model = session.openModel(props.fileName, source.value)
  editor = monaco.editor.create(container.value, {
    model,
    theme: themeOf(),
    automaticLayout: true,
    minimap: { enabled: false }
  })
  session.restoreView(props.fileName, editor)
  markedLines = editor.createDecorationsCollection()
  // Monaco binds Ctrl/Cmd+Enter to "insert line below". An action takes the key before it and tells the browser that it is handled.
  editor.addAction({
    id: 'mokapi.run-script',
    label: 'Run script',
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter],
    run: () => emit('run')
  })
  editor.onDidChangeModelContent(() => {
    if (model && model.getValue() !== source.value) source.value = model.getValue()
  })
  // the model may come from an earlier visit and the source has changed since then
  if (model.getValue() !== source.value) replaceContent(source.value)
  showMarkers()
  if (goToErrorWhenReady) goToError()
})

watch(source, (value) => {
  if (model && model.getValue() !== value) replaceContent(value)
})
watch(theme, () => monaco?.editor.setTheme(themeOf()))
// Every poll brings a new array with the same error. Setting the marker again closes its hover, so it is set when the error is another.
watch(() => JSON.stringify(props.markers ?? []), showMarkers)

// The cursor goes to the marked line. The editor may be hidden until now (below 760 px), so it measures itself first.
function goToError() {
  if (!editor) {
    goToErrorWhenReady = true
    return
  }
  const line = markedLines?.getRange(0)?.startLineNumber
  if (line === undefined) return
  editor.layout()
  editor.setPosition({ lineNumber: line, column: 1 })
  editor.revealLineInCenter(line)
  editor.focus()
}
defineExpose({ goToError })

// The model stays, so the next editor of this script finds its undo steps; cursor and scroll position are saved with the name.
onBeforeUnmount(() => {
  if (editor) {
    session?.rememberView(props.fileName, editor)
    editor.dispose()
  }
})
</script>

<template>
  <div ref="container" class="script-editor" aria-label="Script editor"></div>
</template>
