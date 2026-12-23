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

const { theme } = useTheme()
const container = shallowRef<HTMLElement>()
let monaco: typeof Monaco | undefined
let editor: Monaco.editor.IStandaloneCodeEditor | undefined
let model: Monaco.editor.ITextModel | undefined

const languageOf = (fileName: string) => (fileName.endsWith('.ts') ? 'typescript' : 'javascript')
const themeOf = () => (theme.value === 'light' ? 'vs' : 'vs-dark')

function showMarkers() {
  if (!monaco || !model) return
  monaco.editor.setModelMarkers(model, 'mokapi', (props.markers ?? []).map((m) => ({
    severity: monaco!.MarkerSeverity.Error,
    message: m.message,
    startLineNumber: m.line,
    startColumn: m.column ?? 1,
    endLineNumber: m.line,
    endColumn: m.column ? m.column + 1 : model!.getLineMaxColumn(m.line)
  })))
}

onMounted(async () => {
  if (import.meta.env.SSR) return
  const { loadMonaco } = await import('@/composables/playground-monaco')
  monaco = await loadMonaco()
  if (!container.value) return // unmounted while Monaco was loading

  model = monaco.editor.createModel(source.value, languageOf(props.fileName), monaco.Uri.parse('file:///' + props.fileName))
  editor = monaco.editor.create(container.value, {
    model,
    theme: themeOf(),
    automaticLayout: true,
    minimap: { enabled: false }
  })
  editor.onDidChangeModelContent(() => {
    if (model && model.getValue() !== source.value) source.value = model.getValue()
  })
  showMarkers()
})

watch(source, (value) => {
  if (model && model.getValue() !== value) model.setValue(value)
})
watch(theme, () => monaco?.editor.setTheme(themeOf()))
watch(() => props.markers, showMarkers, { deep: true })

onBeforeUnmount(() => {
  editor?.dispose()
  model?.dispose()
})
</script>

<template>
  <div ref="container" class="script-editor" aria-label="Script editor"></div>
</template>

<style scoped>
.script-editor {
  height: 100%;
  min-height: 300px;
}
</style>
