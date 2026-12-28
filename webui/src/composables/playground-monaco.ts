// Loaded only through a dynamic import from ScriptEditor.vue, so Monaco ends up in its own chunk
// that the dashboard fetches on the playground route only. Importing it from the website's
// server-side render (`vite build --ssr`) would pull Monaco and its workers in for nothing.
import * as monaco from 'monaco-editor/editor/editor.api.js'
// editor.api.js has no editor features: these are the ones a script editor needs (completion, hover
// with the error message, signature help, comment, find, bracket matching, line commands), picked from
// editor.main.js instead of importing the whole thing
import 'monaco-editor/editor/contrib/bracketMatching/browser/bracketMatching.js'
import 'monaco-editor/editor/contrib/comment/browser/comment.js'
import 'monaco-editor/editor/contrib/find/browser/findController.js'
import 'monaco-editor/editor/contrib/hover/browser/hoverContribution.js'
import 'monaco-editor/editor/contrib/linesOperations/browser/linesOperations.js'
import 'monaco-editor/editor/contrib/parameterHints/browser/parameterHints.js'
import 'monaco-editor/editor/contrib/snippet/browser/snippetController2.js'
import 'monaco-editor/editor/contrib/suggest/browser/suggestController.js'
import 'monaco-editor/languages/definitions/typescript/register.js'
import 'monaco-editor/languages/definitions/javascript/register.js'
import { javascriptDefaults, typescriptDefaults } from 'monaco-editor/languages/features/typescript/register.js'
import EditorWorker from 'monaco-editor/editor/editor.worker.js?worker'
import TypeScriptWorker from 'monaco-editor/languages/features/typescript/ts.worker.js?worker'
import { registerMokapiTypes } from './playground-types'

self.MonacoEnvironment = {
  getWorker: (_workerId, label) =>
    label === 'typescript' || label === 'javascript' ? new TypeScriptWorker() : new EditorWorker()
}

let typesRegistered: Promise<void> | undefined

const languageOf = (name: string) => (name.endsWith('.ts') ? 'typescript' : 'javascript')

// The model of a script outlives the editor that shows it: when the view is mounted again (every address and tab switch) the new
// editor takes the model of the name, with the steps to undo. A model that doesn't exist yet is created from the source.
export function openModel(name: string, source: string) {
  const uri = monaco.Uri.parse('file:///' + name)
  return monaco.editor.getModel(uri) ?? monaco.editor.createModel(source, languageOf(name), uri)
}

// What an editor shows besides the text, per script: cursor, selection and scroll position
const viewStates = new Map<string, monaco.editor.ICodeEditorViewState | null>()

export function rememberView(name: string, editor: monaco.editor.IStandaloneCodeEditor) {
  viewStates.set(name, editor.saveViewState())
}

export function restoreView(name: string, editor: monaco.editor.IStandaloneCodeEditor) {
  const state = viewStates.get(name)
  if (state) {
    editor.restoreViewState(state)
  }
}

export function loadMonaco() {
  typesRegistered ??= registerMokapiTypes([typescriptDefaults, javascriptDefaults])
  return typesRegistered.then(() => monaco)
}
