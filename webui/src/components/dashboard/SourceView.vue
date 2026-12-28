<script setup lang="ts">
import { computed, getCurrentInstance, ref, watch } from 'vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { VAceEditor } from 'vue3-ace-editor'
import '@/plugins/ace-editor/ace-config'
import HexEditor from '../HexEditor.vue'
import { Range } from 'ace-builds'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import { useTheme } from '@/composables/theme'
import { downloadFile } from '@/composables/download-file'

interface AceMouseEvent {
  domEvent: MouseEvent
  getDocumentPosition(): { row: number }
}

const props = withDefaults(defineProps<{
  source: Source
  filename?: string
  url?: string
  deprecated?: boolean
  height?: number
  maxHeight?: number
  hideContentType?: boolean
  hideHeader?: boolean
  readonly?: boolean
  size?: number
  truncated?: boolean
  // A line number selects a line and writes it into the URL (`#L3`), which every source view of the
  // page reads. A page with several source views side by side turns this off: each marks its own
  // lines, and the URL stays as it is.
  lineLinks?: boolean
  // the line of an error in the content, 1-based, see `goToErrorLine`
  errorLine?: number
}>(), { readonly: true, lineLinks: true })

const preview = ref<HTMLElement>()
const binary = ref<HTMLElement>()

const emit = defineEmits<{
  (e: 'update', value: { content: string, type: string}): void,
  (e: 'switch', value: 'preview' | 'binary'): void
}>()

const route = useRoute();
const router = useRouter();
const { getLanguage } = usePrettyLanguage()
const { format } = usePrettyBytes()

const current = ref<{data: Data, type: string}>()
if (props.source.preview) {
  current.value = { data: props.source.preview, type: 'preview' }
} else if (props.source.binary) {
  current.value = { data: props.source.binary, type: 'binary' }
} else {
  throw new Error('preview and binary not defined')
}
watch(() => props.source, (source) => {
    if (!current.value) {
      return
    }
    
    if (current.value?.type === 'preview') {
      current.value.data = source.preview!
    } else {
      current.value.data = source.binary!
    }
}, { deep: true })

const lines = computed(() => {
  let content = props.source.preview?.content
  if (props.source.binary) {
    content = props.source.binary.content
  }
  return content?.split('\n').length ?? 0
})

const size = computed(() => {
  if (props.size) {
    return format(props.size)
  }

  let content = props.source.preview?.content
  if (props.source.binary) {
    content = props.source.binary.content
  }
  const size = new TextEncoder().encode(content).length;
  return format(size)
})

const viewHeight = computed(() => {
  if (props.height) {
    return props.height
  }
  if (props.readonly) {
    const height = lines.value * 23 + 10
    if (props.maxHeight && height > props.maxHeight) {
      return props.maxHeight
    }
    return Math.max(height, 250)
  }
  return 500
})

const { theme: pageTheme } = useTheme()
const theme = computed(() => `mokapi-${pageTheme.value}`)

function download(event: MouseEvent) {
  downloadFile(props.filename || 'file.dat', current.value?.data.contentType ?? '', current.value?.data.content ?? '')
  event.preventDefault()
}

function copyToClipboard(event: MouseEvent) {
  navigator.clipboard.writeText(current.value?.data.content ?? '')
  event.preventDefault()
}

function switchPreview() {
  current.value = { data: props.source.preview!, type: 'preview' }
  preview.value?.classList.add('active')
  binary.value?.classList.remove('active')
  emit('switch', 'preview')
}
function switchCode() {
  current.value = { data: props.source.binary!, type: 'binary' }
  binary.value?.classList.add('active')
  preview.value?.classList.remove('active')
  emit('switch', 'binary')
}
const editor = ref<typeof VAceEditor | null>(null)
let lineSelectionMarker: number | null = null // persistent marker id

function updateSelectionDirect(startRow: number, endRow: number) {
  if (!editor.value) return
  const session = editor.value.session

  if (lineSelectionMarker !== null) {
    session.removeMarker(lineSelectionMarker)
  }

  lineSelectionMarker = session.addMarker(
    new Range(startRow, 0, endRow, Infinity),
    'marker',
    'fullLine',
    false // back layer
  )

  updateGutterMarker(startRow);
}

function updateGutterMarker(startRow: number) {
  if (!editor.value) return

  const session = editor.value.session

  // remove old annotation for simplicity
  session.clearAnnotations()

  // prepare annotations array
  const annotations = []
  for (let row = startRow; row <= startRow; row++) {
    annotations.push({
      row,
      column: 0,
      text: `Line ${row+1}`,
      type: 'info'        // "error" | "warning" | "info"
    })
  }

  session.setAnnotations(annotations)
}

const startRow = ref<number | undefined>()
let marked: { from: number, to: number } | null = null

// Without line links the selection belongs to this editor only: marking the same line again removes it.
function toggleSelection(from: number, to: number) {
  if (marked && marked.from === from && marked.to === to) {
    clearSelection()
    return
  }
  marked = { from, to }
  updateSelectionDirect(from, to)
}

function clearSelection() {
  if (!editor.value) return
  const session = editor.value.session
  if (lineSelectionMarker !== null) {
    session.removeMarker(lineSelectionMarker)
    lineSelectionMarker = null
  }
  session.clearAnnotations()
  marked = null
  startRow.value = undefined
}

const onEditorInit = (e: typeof VAceEditor) => {
  editor.value = e
  e.setOptions({
    readOnly: props.readonly
  });

  applyHashSelection();
  markErrorLine();

  // Gutter drag logic
  editor.value.on('guttermousedown', (e: AceMouseEvent) => {
    const row = e.getDocumentPosition().row
    let from: number
    let to: number
    if (e.domEvent.shiftKey && startRow.value !== undefined) {
      from = Math.min(startRow.value, row)
      to = Math.max(startRow.value, row)
    } else {
      from = row
      to = row
    }

    if (!props.lineLinks) {
      if (!e.domEvent.shiftKey) {
        startRow.value = row
      }
      toggleSelection(from, to)
      return
    }

    // Update URL hash without triggering remount issues
    let hash = from === to ? `#L${from + 1}` : `#L${from + 1}:L${to + 1}`
    if (route.hash === hash) {
      hash = ''
    }
    router.replace({ 
      name: route.name,
      params: route.params,
      // a page that holds its state in the query (the search, a log with a selected row) keeps it
      query: route.query,
      hash
    })
    updateSelectionDirect(from, to)
  })
};

// Parse route.hash and update marker
function applyHashSelection() {
  if (!props.lineLinks || !editor.value) return
  const m = route.hash.match(/L([0-9]+)(:L([0-9]+))?/)
  if (!m) {
    // the line went away while the view stays, e.g. with Back
    if (startRow.value !== undefined) {
      clearSelection()
    }
    return
  }

  startRow.value = Number(m[1]) - 1
  const endRow = Number(m[3] || m[1]) - 1
  updateSelectionDirect(startRow.value, endRow)
  revealRow(startRow.value)
}

// Brings the row selected through the URL into view: the editor scrolls itself when it has a
// maximum height, otherwise the page scrolls. Both only move if the row is not visible yet,
// so opening a link to a visible line does not jump. It waits for Ace's next render, which draws
// the marker that the page scroll needs.
function revealRow(row: number) {
  const aceEditor = editor.value!
  aceEditor.renderer.once('afterRender', () => {
    if (!aceEditor.isRowFullyVisible(row)) {
      aceEditor.scrollToLine(row, true, false)
      aceEditor.renderer.updateFull(true) // render the marker now, the page scroll needs its position
    }
    aceEditor.container.querySelector('.marker')?.scrollIntoView({ block: 'nearest' })
  })
}

// The line of an error has a mark of its own, which a selected line doesn't replace. A line past the end of the
// content, such as the end of a file that stops too early, is marked on the last line.
let errorMark: { id: number, row: number } | undefined

function markErrorLine() {
  if (!editor.value) return
  const session = editor.value.session
  if (errorMark) {
    session.removeMarker(errorMark.id)
    session.removeGutterDecoration(errorMark.row, 'error-line')
    errorMark = undefined
  }
  if (props.errorLine) {
    const row = Math.min(props.errorLine, session.getLength()) - 1
    errorMark = { id: session.addMarker(new Range(row, 0, row, Infinity), 'error-marker', 'fullLine', false), row }
    session.addGutterDecoration(row, 'error-line')
  }
}

// after the editor has the new content, the last line may be another one
watch([() => props.errorLine, () => current.value?.data.content], markErrorLine, { flush: 'post' })

// Scrolls to the marked line, each time: the address stays, so it can't be asked through the hash.
function goToErrorLine() {
  const aceEditor = editor.value
  if (!aceEditor || !errorMark) return
  const { row } = errorMark
  if (!aceEditor.isRowFullyVisible(row)) {
    aceEditor.scrollToLine(row, true, false)
  }
  aceEditor.renderer.updateFull(true) // the marker of a line out of view has no element yet
  aceEditor.container.querySelector('.error-marker')?.scrollIntoView({ block: 'center' })
}

defineExpose({ goToErrorLine })

watch(
  () => route.hash,
  () => {
    applyHashSelection()
  }
)
</script>

<template>
  <section aria-label="Source" class="source-view">
    <div class="header" v-if="!hideHeader">
      <div class="view controls" v-if="source.preview && source.binary">
        <button ref="preview" type="button" class="btn btn-link active" @click="switchPreview()">JSON</button>
        <button ref="binary" type="button" class="btn btn-link" @click="switchCode()">Binary</button>
      </div>
      <div class="info">
        <span style="" v-if="!hideContentType" aria-label="Content Type">{{ current?.data.contentTypeTitle ?? current?.data.contentType }}</span>
        <span aria-label="Lines of Code" v-if="!source.binary">{{ lines }} {{ lines === 1 ? 'line' : 'lines' }} {{ truncated ? '(truncated)' : '' }}</span>
        <span aria-label="Size of Code">{{ size }}</span>
        <span v-if="deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span>
        <span v-if="current?.data.description">{{ current?.data.description }}</span>
      </div>
      <div class="controls">
        <a  v-if="url" :href="url">Raw</a>
        <button type="button" class="btn btn-link" @click="copyToClipboard" title="Copy raw content" aria-label="Copy raw content"><span class="bi bi-copy"></span></button>
        <button type="button" class="btn btn-link" @click="download" title="Download raw content" aria-label="Download raw content"><span class="bi bi-download"></span></button>
      </div>
    </div>
    <section class="source" aria-label="Content" :class="getLanguage(current?.data.contentType!)" v-if="current?.type == 'preview' && (current.data.content || !readonly)">
      <v-ace-editor
        :id="getCurrentInstance()?.uid"
        :value="current?.data.content!"
        @update:value="emit('update', { content: $event, type: current?.type! })"
        :lang="getLanguage(current?.data.contentType!)"
        :theme="theme"
        style="font-size: 16px;"
        :style="`height: ${viewHeight}px`"
        @init="onEditorInit"
      />
    </section>
    <section class="source" aria-label="Binary" v-else-if="current?.type == 'binary' && (source.binary || !readonly)" :class="'ace-'+theme">
      <HexEditor :data="source.binary?.content ?? ''" :style="`height: ${viewHeight}px`" @update="emit('update', { content: $event, type: 'binary'})" :readonly="readonly" />
    </section>
  </section>
</template>

<style scoped>
/* `scrollIntoView` of a marked line must scroll the page only. The layer of the text hides what overflows it,
   but it could still be scrolled, and the text would move away from its line numbers. */
.source-view :deep(.ace_scroller) {
  overflow: clip;
}
.source-view .header {
  padding: 8px;
  border: 2px solid var(--source-border);
  border-radius: 6px 6px 0 0;
  color: var(--color-text-light);
  display: flex;

}
.source-view .header .info span {
  vertical-align: middle;
  line-height: 30px;
}
.source-view .header .controls {
  border: 2px solid var(--source-border);
  border-radius: 6px;
}
.source-view .header .view {
  margin-right: 7px;
}
.source-view .header .controls:not(.view) {
  margin-left: auto;
}
/* in little room the text beside the buttons wraps, not the buttons */
.source-view .header .controls {
  flex-shrink: 0;
  white-space: nowrap;
  align-self: center;
}
.source-view .header button {
  background: none !important;
  font-size: 0.9rem;
  vertical-align: middle;
  color: var(--source-header-color);
  display: inline-grid;
  place-content: center;
  border-right: 2px solid var(--source-border);
}
.source-view .header .controls > a {
  font-size: 0.9rem;
  border-right: 2px solid var(--source-border);
  border-top-left-radius: 6px;
  border-bottom-left-radius: 6px;
}
.source-view .header button.active {
  background-color: black !important;
  outline: 2px solid var(--source-border);
  border-radius: 6px;
}
.source-view .header .controls > button, .header .controls > a {
  padding: 5px 8px;
  height: 28px;
  line-height: 18px;
  position: relative;
  text-decoration: none;
  border-top-right-radius: 0;
  border-bottom-right-radius: 0;
}
.source-view .header .controls > button + button, .header .controls > a + a {
  border-top-left-radius: 0;
  border-bottom-left-radius: 0;
}
.source-view .header .controls > button:last-child, .header .controls > a:last-child {
  border-top-right-radius: 6px;
  border-bottom-right-radius: 6px;
}
.source-view .header .controls a {
  display: inline-block;
  box-sizing: border-box;
  vertical-align: middle;
}
.source-view .header .controls > *:last-child {
  border-right: 0;
}
.source-view .header span + span::before {
  content: ' · ';
}
.source-view .header .controls > *:hover:not(.active) {
  background-color: var(--source-header-background-active) !important;
}
.source-view .source {
  border: 2px solid var(--source-border);
  border-top: 0;
  border-radius: 0 0 6px 6px;
  overflow: hidden;
  color: var(--color-text);
}
.source-view .source pre {
  margin-bottom: 0;
  background-color: transparent;
}
.source-view .source pre .hljs {
  border-radius: 0 0 6px 6px;
  padding-left: 0.5rem;
}
.source-view .source code {
  display: inline-block;
  min-width: 100%;
}
</style>

<style>
.source .hljs-deletion {
  background-color: transparent;
  color: #C9D1DE;
}
.source-view .marker, .source-view .ace_marker-layer .ace_selection {
  position:absolute;
  background-color: rgba(56, 139, 253, 0.15);
  z-index:20
}
[data-theme="light"] .source-view .marker, .source-view .ace_marker-layer .ace_selection {
  background-color: rgba(9, 105, 218, 0.12);
}
.source-view .ace_marker-layer .error-marker {
  position: absolute;
  background-color: color-mix(in srgb, var(--layout-status-error) 20%, transparent);
  z-index: 19;
}
.source-view .ace_gutter-cell.error-line {
  background-color: color-mix(in srgb, var(--layout-status-error) 20%, transparent);
  color: var(--layout-status-error);
  font-weight: 700;
}
.source-view .marker {
  scroll-margin-top: calc(var(--header-height) + 1rem);
}
.ace_gutter-cell {
  cursor: pointer;
}
.ace_gutter-cell.ace_info,
.ace_gutter-cell.ace_warning,
.ace_gutter-cell.ace_error {
  background-image: none !important;
}
.ace_gutter-cell.ace_info .ace_icon::before {
  font-family: bootstrap-icons;
  content: "\F5D4";
  display: inline-block;
  width: 20px;
  text-align: center;
  margin-right: 1px;
  border: 1px solid black;
  border-radius: 3px;
  margin-left: 3px;
  padding-inline: 1px;
}
</style>